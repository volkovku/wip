package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func ListUsage(db *sql.DB) rpc.UsageLister {
	return func(ctx context.Context, s rpc.UsageSelector) (rpc.UsagePage, error) {
		page := rpc.UsagePage{SessionID: s.SessionID, Group: s.Group, Offset: s.Offset, Limit: s.Limit}
		if !s.Valid() {
			return page, rpc.ErrProtocol
		}
		tx, err := beginQueryTransaction(ctx, db, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return page, err
		}
		defer tx.Rollback()
		page.Totals, _, err = usageTotals(ctx, tx, s.SessionID)
		if err != nil {
			return page, err
		}
		if s.Group != "" {
			groups, err := usageGroups(ctx, tx, s)
			page.Groups, page.Omitted = groups.Rows, groups.Omitted
			return page, err
		}
		query := `SELECT actor,worker_id,sample_id,revision,observed_at,task_id,step_id,stage,input_tokens,cached_input_tokens,output_tokens,coalesce(reason,'')
 FROM usage_samples WHERE session_id=?`
		args := []any{s.SessionID}
		if s.WorkerID != "" {
			query += " AND worker_id=? AND sample_id=?"
			args = append(args, s.WorkerID, s.SampleID)
		} else {
			query += " ORDER BY ordinal LIMIT ? OFFSET ?"
			args = append(args, s.Limit, s.Offset)
		}
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return page, err
		}
		defer rows.Close()
		for rows.Next() {
			var r rpc.UsageReport
			var observed int64
			if err := rows.Scan(&r.Actor, &r.WorkerID, &r.SampleID, &r.Revision, &observed, &r.TaskID, &r.StepID, &r.Stage, &r.Input, &r.Cached, &r.Output, &r.Reason); err != nil {
				return page, err
			}
			r.ObservedAt = time.UnixMicro(observed).UTC().Format(time.RFC3339Nano)
			page.Samples = append(page.Samples, r)
		}
		if err := rows.Err(); err != nil {
			return page, err
		}
		if s.WorkerID != "" && len(page.Samples) == 0 {
			return page, rpc.ErrUsageNotFound
		}
		if s.WorkerID == "" && page.Totals != nil {
			page.Omitted = max(0, page.Totals.Requests+page.Totals.Gaps-s.Offset-int64(len(page.Samples)))
		}
		return page, nil
	}
}
