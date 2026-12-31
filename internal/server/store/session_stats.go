package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/volkovku/wip/internal/rpc"
)

func SessionStats(db *sql.DB, now func() time.Time) rpc.StatsReader {
	return func(ctx context.Context, params rpc.StatsParams) (result rpc.SessionStats, err error) {
		defer observeQuery(ctx, "read", &err)()
		tx, err := beginQueryTransaction(ctx, db, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return result, err
		}
		defer tx.Rollback()
		var start int64
		var finish sql.NullInt64
		err = tx.QueryRowContext(ctx, `SELECT project_id,started_at,finished_at FROM sessions WHERE session_id=?`, params.SessionID).Scan(&result.ProjectID, &start, &finish)
		if errors.Is(err, sql.ErrNoRows) {
			return result, rpc.ErrSessionNotFound
		}
		if err != nil {
			return result, err
		}
		observed := now().UTC().Truncate(time.Microsecond)
		result.SessionID = params.SessionID
		result.ObservedAt = observed.Format(time.RFC3339Nano)
		result.StartedAt = time.UnixMicro(start).UTC().Format(time.RFC3339Nano)
		end := observed.UnixMicro()
		if finish.Valid {
			end = finish.Int64
			stamp := time.UnixMicro(end).UTC().Format(time.RFC3339Nano)
			result.FinishedAt = &stamp
		}
		result.WallUS = end - start
		result.NonWorkUS = result.WallUS
		result.Coverage = "missing"
		clocks, err := readClocks(ctx, tx, params.SessionID, true)
		if err != nil {
			return result, err
		}
		for _, clock := range clocks.clocks {
			if clock.recorded {
				result.Work = clocks.sessionWork(finish.Valid)
				break
			}
		}
		if result.Work != nil {
			active := result.Work.Elapsed(observed)
			result.ActiveUS = &active
			result.Coverage = "measured"
		}
		history, err := readStatsHistory(ctx, tx, params.SessionID)
		if err != nil {
			return result, err
		}
		history.summarize(&result, clocks, start, end)
		limitStats(&result, params)
		result.Usage, err = ReadUsageSummary(ctx, tx, params.SessionID)
		if err != nil {
			return result, err
		}
		result.Commands, err = readStatsCommands(ctx, tx, params)
		return result, err
	}
}

func limitStats(s *rpc.SessionStats, params rpc.StatsParams) {
	s.Stage = params.Stage
	s.Page.Number = max(1, params.Page)
	s.ActorTotal = len(s.Actors)
	s.SourceTotal = len(s.Sources)
	s.Actors = s.Actors[:min(len(s.Actors), rpc.StatsGroupLimit)]
	s.Sources = s.Sources[:min(len(s.Sources), rpc.StatsGroupLimit)]
	for _, groups := range [][]rpc.StatsGroup{s.Actors, s.Sources} {
		for i := range groups {
			group := &groups[i]
			group.Key, group.Source, group.Truncated = statsLabels(group.Key, group.Source)
		}
	}
	details := s.Details
	s.Details = make([]rpc.StatsDetail, 0, rpc.StatsPageSize)
	for _, detail := range details {
		if s.Stage != "" && detail.Stage != s.Stage {
			continue
		}
		page := int64(s.Page.Total/rpc.StatsPageSize) + 1
		s.Page.Total++
		if page != s.Page.Number {
			continue
		}
		detail.Actor, detail.Source, detail.Truncated = statsLabels(detail.Actor, detail.Source)
		s.Details = append(s.Details, detail)
	}
	s.Page.Omitted = s.Page.Total - len(s.Details)
	last := max(1, int64((s.Page.Total+rpc.StatsPageSize-1)/rpc.StatsPageSize))
	if s.Page.Number > 1 {
		s.Page.Previous = min(last, s.Page.Number-1)
	}
	if s.Page.Number < last {
		s.Page.Next = s.Page.Number + 1
	}
}

func statsLabels(actor string, source *rpc.Source) (string, *rpc.Source, bool) {
	truncated := false
	clip := func(value string) string {
		if len(value) <= rpc.StatsLabelLimit {
			return value
		}
		truncated = true
		n := rpc.StatsLabelLimit
		for !utf8.RuneStart(value[n]) {
			n--
		}
		return value[:n]
	}
	actor = clip(actor)
	if source != nil {
		source = &rpc.Source{Revision: clip(source.Revision), Digest: clip(source.Digest)}
	}
	return actor, source, truncated
}
