package store

import (
	"context"
	"database/sql"
	"github.com/volkovku/wip/internal/rpc"
)

func ShowCheckpoint(db *sql.DB) rpc.CheckpointReader {
	return func(ctx context.Context, id string) (rpc.CheckpointResult, error) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return rpc.CheckpointResult{}, err
		}
		defer tx.Rollback()
		result, err := latestCheckpoint(ctx, tx, id)
		if err != nil {
			return result, err
		}
		if result.EventID == 0 {
			return result, rpc.ErrCheckpointNotFound
		}
		result.LatestReview, err = lastSessionReview(ctx, tx, id)
		if err != nil || result.LatestReview == nil {
			return result, err
		}
		w, err := readWorkflow(ctx, tx, id, 0)
		result.ReviewSuperseded = !w.reviewCurrent
		return result, err
	}
}

func latestCheckpoint(ctx context.Context, tx *sql.Tx, id string) (rpc.CheckpointResult, error) {
	result := rpc.CheckpointResult{StartResult: rpc.StartResult{SessionID: id}}
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT project_id,coalesce(c.event_id,0),c.report FROM sessions s
LEFT JOIN checkpoints c ON c.event_id=(SELECT max(event_id) FROM checkpoints WHERE session_id=s.session_id)
WHERE s.session_id=?`, id).Scan(&result.ProjectID, &result.EventID, &raw)
	if err == sql.ErrNoRows {
		return result, rpc.ErrSessionNotFound
	}
	if err != nil || raw == nil {
		return result, err
	}
	result.Report, err = rpc.DecodeCheckpointReport(raw)
	return result, err
}

func lastSessionReview(ctx context.Context, tx *sql.Tx, id string) (*rpc.ReviewReport, error) {
	var raw []byte
	err := tx.QueryRowContext(ctx, "SELECT report FROM session_reviews WHERE session_id=? ORDER BY event_id DESC LIMIT 1", id).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return rpc.ParseReview(raw)
}
