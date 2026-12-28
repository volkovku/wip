package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/volkovku/wip/internal/rpc"
)

type Deletion struct {
	SessionID, ProjectID, Issue, State string
	Confirmation                       string
	Deleted                            bool
}

// SessionDeletion previews deletion when confirmation is empty or stale.
// The immediate transaction serializes confirmation and deletion with writes.
func SessionDeletion(ctx context.Context, db *sql.DB, id, confirmation string) (Deletion, error) {
	view := Deletion{SessionID: id}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return view, err
	}
	defer tx.Rollback()
	var event, invocation, running int64
	err = tx.QueryRowContext(ctx, `SELECT project_id,issue_value,
 CASE WHEN finished_at IS NOT NULL THEN 'finished'
      WHEN EXISTS (SELECT 1 FROM session_pauses WHERE session_id=?1) THEN 'paused'
      ELSE 'open' END,
 (SELECT coalesce(max(event_id),0) FROM events WHERE session_id=?1),
 (SELECT coalesce(max(invocation_id),0) FROM command_invocations WHERE session_id=?1),
 (SELECT count(*) FROM command_invocations WHERE session_id=?1 AND outcome='running')
 FROM sessions WHERE session_id=?1`, id).Scan(&view.ProjectID, &view.Issue, &view.State, &event, &invocation, &running)
	if errors.Is(err, sql.ErrNoRows) {
		return view, rpc.ErrSessionNotFound
	}
	if err != nil {
		return view, err
	}
	view.Confirmation = fmt.Sprintf("%s.%d.%d.%d", id, event, invocation, running)
	if confirmation != view.Confirmation {
		return view, nil
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE session_id=?", id); err != nil {
		return view, err
	}
	if err := tx.Commit(); err != nil {
		return view, err
	}
	view.Deleted = true
	return view, nil
}
