package store

import (
	"context"
	"crypto/sha256"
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
	view, err = readDeletion(ctx, tx, id)
	if err != nil || confirmation != view.Confirmation {
		return view, err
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

func readDeletion(ctx context.Context, tx *sql.Tx, id string) (Deletion, error) {
	view := Deletion{SessionID: id}
	var event, invocation, running int64
	err := tx.QueryRowContext(ctx, `SELECT project_id,issue_value,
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
	return view, nil
}

type BulkDeletion struct {
	Sessions     []Deletion
	Confirmation string
	Deleted      bool
}

// DeleteSelection binds the entire ordered selection to its current evidence.
// A missing session invalidates the whole review, including the remaining rows.
func DeleteSelection(ctx context.Context, db *sql.DB, ids []string, confirmation string) (BulkDeletion, error) {
	var view BulkDeletion
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return view, err
	}
	defer tx.Rollback()
	digest := sha256.New()
	missing := false
	for _, id := range ids {
		session, err := readDeletion(ctx, tx, id)
		if errors.Is(err, rpc.ErrSessionNotFound) {
			missing = true
		} else if err != nil {
			return view, err
		}
		view.Sessions = append(view.Sessions, session)
		fmt.Fprintln(digest, session.Confirmation)
	}
	if missing {
		return view, nil
	}
	view.Confirmation = fmt.Sprintf("%x", digest.Sum(nil))
	if confirmation != view.Confirmation {
		return view, nil
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE session_id=?", id); err != nil {
			return view, err
		}
	}
	if err := tx.Commit(); err != nil {
		return view, err
	}
	view.Deleted = true
	return view, nil
}
