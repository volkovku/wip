package store

import (
	"context"
	"database/sql"

	"github.com/volkovku/wip/internal/rpc"
)

func UsageSummary(db *sql.DB) rpc.UsageReader {
	return func(ctx context.Context, session string) (rpc.UsageResult, error) {
		tx, err := beginQueryTransaction(ctx, db, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return rpc.UsageResult{}, err
		}
		defer tx.Rollback()
		summary, err := ReadUsageSummary(ctx, tx, session)
		return rpc.UsageResult{SessionID: session, Usage: summary}, err
	}
}

// ReadUsageSummary uses the caller's snapshot, including for dashboard and
// statistics queries. A nil result indicates no reports for an existing session.
func ReadUsageSummary(ctx context.Context, tx *sql.Tx, sessionID string) (*rpc.UsageSummary, error) {
	totals, workers, err := usageTotals(ctx, tx, sessionID)
	if err != nil || totals == nil {
		return nil, err
	}
	summary := &rpc.UsageSummary{Totals: *totals, Workers: workers}
	for group, dest := range map[string]*rpc.UsageGroups{"actor": &summary.Actors, "worker": &summary.ByWorker, "task": &summary.Tasks, "stage": &summary.Stages, "excluded": &summary.Excluded} {
		*dest, err = usageGroups(ctx, tx, rpc.UsageSelector{SessionID: sessionID, Group: group, Limit: 20})
		if err != nil {
			return nil, err
		}
	}
	peaks, err := usagePeaks(ctx, tx, sessionID, false)
	if err != nil {
		return nil, err
	}
	if len(peaks) > 0 {
		summary.Peak = &peaks[0]
	}
	summary.TopUncached, err = usagePeaks(ctx, tx, sessionID, true)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT reason,count(*) FROM usage_samples WHERE session_id=? AND reason IS NOT NULL GROUP BY reason ORDER BY reason`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	summary.Gaps = []rpc.UsageGap{}
	for rows.Next() {
		var gap rpc.UsageGap
		if err := rows.Scan(&gap.Reason, &gap.Count); err != nil {
			return nil, err
		}
		summary.Gaps = append(summary.Gaps, gap)
	}
	return summary, rows.Err()
}

const usageCounters = `count(input_tokens), count(reason), coalesce(sum(input_tokens),0), coalesce(sum(output_tokens),0),
 count(cached_input_tokens), coalesce(sum(input_tokens) FILTER (WHERE cached_input_tokens IS NOT NULL),0),
 sum(cached_input_tokens), sum(input_tokens-cached_input_tokens)`

func usageFields(t *rpc.UsageTotals) []any {
	return []any{&t.Requests, &t.Gaps, &t.Input, &t.Output, &t.KnownRequests, &t.KnownInput, &t.Cached, &t.Uncached}
}

func finishUsage(t *rpc.UsageTotals) {
	t.Partial = t.Gaps > 0 || t.KnownRequests < t.Requests
	if t.KnownInput > 0 && t.Cached != nil {
		share := float64(*t.Cached) / float64(t.KnownInput)
		t.Share = &share
	}
}

func usageTotals(ctx context.Context, tx *sql.Tx, session string) (*rpc.UsageTotals, int64, error) {
	var totals rpc.UsageTotals
	var workers int64
	var exists bool
	err := tx.QueryRowContext(ctx, `SELECT `+usageCounters+`,count(DISTINCT worker_id) FILTER (WHERE input_tokens IS NOT NULL),
 EXISTS(SELECT 1 FROM sessions WHERE session_id=?1) FROM usage_samples WHERE session_id=?1`, session).Scan(append(usageFields(&totals), &workers, &exists)...)
	if err != nil {
		return nil, 0, err
	}
	if !exists {
		return nil, 0, rpc.ErrSessionNotFound
	}
	if totals.Requests == 0 && totals.Gaps == 0 {
		return nil, 0, nil
	}
	finishUsage(&totals)
	return &totals, workers, nil
}

func usageGroups(ctx context.Context, tx *sql.Tx, s rpc.UsageSelector) (rpc.UsageGroups, error) {
	groups := rpc.UsageGroups{Rows: []rpc.UsageGroup{}}
	key, filter := "", ""
	switch s.Group {
	case "actor":
		key = "actor"
	case "worker":
		key = "worker_id"
	case "task":
		key = "coalesce(cast(task_id AS TEXT),'session')"
	case "stage":
		key = "stage"
	case "excluded":
		key, filter = "worker_id", " AND reason='excluded_worker'"
	default:
		return groups, rpc.ErrProtocol
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+key+`, `+usageCounters+`, count(*) OVER ()
 FROM usage_samples WHERE session_id=?`+filter+` GROUP BY `+key+` ORDER BY sum(input_tokens) DESC, 1 LIMIT ? OFFSET ?`, s.SessionID, s.Limit, s.Offset)
	if err != nil {
		return groups, err
	}
	defer rows.Close()
	var count int64
	for rows.Next() {
		var group rpc.UsageGroup
		dest := append([]any{&group.Name}, usageFields(&group.UsageTotals)...)
		if err := rows.Scan(append(dest, &count)...); err != nil {
			return groups, err
		}
		finishUsage(&group.UsageTotals)
		groups.Rows = append(groups.Rows, group)
	}
	groups.Omitted = max(0, count-s.Offset-int64(len(groups.Rows)))
	return groups, rows.Err()
}

func usagePeaks(ctx context.Context, tx *sql.Tx, session string, uncached bool) ([]rpc.UsagePeak, error) {
	query := `SELECT worker_id,sample_id,input_tokens,input_tokens-cached_input_tokens
 FROM usage_samples WHERE session_id=? AND input_tokens IS NOT NULL ORDER BY input_tokens DESC,worker_id,sample_id LIMIT 1`
	if uncached {
		query = `SELECT worker_id,sample_id,input_tokens,input_tokens-cached_input_tokens
 FROM usage_samples WHERE session_id=? AND cached_input_tokens IS NOT NULL ORDER BY input_tokens-cached_input_tokens DESC,worker_id,sample_id LIMIT 5`
	}
	rows, err := tx.QueryContext(ctx, query, session)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	peaks := []rpc.UsagePeak{}
	for rows.Next() {
		var peak rpc.UsagePeak
		if err := rows.Scan(&peak.WorkerID, &peak.SampleID, &peak.Input, &peak.Uncached); err != nil {
			return nil, err
		}
		peaks = append(peaks, peak)
	}
	return peaks, rows.Err()
}
