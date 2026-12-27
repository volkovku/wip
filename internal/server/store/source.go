package store

import (
	"context"
	"database/sql"
	"github.com/volkovku/wip/internal/rpc"
)

// CurrentSource uses only reported pairs. Older reports without both identifiers
// remain readable but cannot replace an identified snapshot.
func CurrentSource(ctx context.Context, tx *sql.Tx, id string, revision int64) (*rpc.Source, error) {
	source, _, err := sourceRun(ctx, tx, id, revision)
	return source, err
}

// Keep the boundary of the current run so an A → B → A sequence cannot
// resurrect an approval from the first A.
func sourceRun(ctx context.Context, tx *sql.Tx, id string, revision int64) (*rpc.Source, int64, error) {
	// A late suite can be recorded in history, but only a verified checkpoint
	// or a new final review can release the last successful final correction.
	rows, err := tx.QueryContext(ctx, `WITH corrected AS (
 SELECT a.event_id,json_extract(a.report,'$.source_revision') AS base,json_extract(a.report,'$.source_digest') AS digest
 FROM review_activity a JOIN events e USING(event_id)
 WHERE a.session_id=?1 AND a.revision=?2 AND a.task_id IS NULL AND e.kind='correction-check' AND json_extract(a.report,'$.outcome')='passed'
 AND NOT EXISTS (SELECT 1 FROM session_reviews WHERE session_id=?1 AND revision=?2 AND event_id>a.event_id)
 AND NOT EXISTS (SELECT 1 FROM checkpoints WHERE session_id=?1 AND revision=?2 AND event_id>a.event_id AND trim(json_extract(report,'$.verified_digest'))<>'')
 ORDER BY a.event_id DESC LIMIT 1
 )
 SELECT event_id,base,digest FROM (
SELECT event_id,json_extract(report,'$.source_revision') AS base,json_extract(report,'$.source_digest') AS digest
FROM check_reports WHERE session_id=?1 AND revision=?2 AND task_id IS NULL
 AND NOT EXISTS (SELECT 1 FROM corrected c WHERE c.event_id<check_reports.event_id AND
 (c.base<>json_extract(check_reports.report,'$.source_revision') OR c.digest<>json_extract(check_reports.report,'$.source_digest')))
UNION ALL
SELECT event_id,json_extract(report,'$.source_revision'),json_extract(report,'$.source_digest')
FROM session_reviews WHERE session_id=?1 AND revision=?2
UNION ALL
SELECT event_id,json_extract(report,'$.base_commit'),json_extract(report,'$.verified_digest')
FROM checkpoints WHERE session_id=?1 AND revision=?2
UNION ALL
SELECT a.event_id,json_extract(a.report,'$.source_revision'),json_extract(a.report,'$.source_digest')
FROM review_activity a JOIN events e USING(event_id) WHERE a.session_id=?1 AND a.revision=?2 AND e.kind='correction-check' AND json_extract(a.report,'$.outcome')='passed'
) WHERE trim(base)<>'' AND trim(digest)<>'' ORDER BY event_id DESC`, id, revision)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var current *rpc.Source
	for rows.Next() {
		var event int64
		var source rpc.Source
		if err := rows.Scan(&event, &source.Revision, &source.Digest); err != nil {
			return nil, 0, err
		}
		if current == nil {
			current = &source
		}
		if *current != source {
			return current, event, nil
		}
	}
	return current, 0, rows.Err()
}

func requireBase(ctx context.Context, tx *sql.Tx, id string, base *string) error {
	if base == nil {
		return nil
	}
	var saved string
	err := tx.QueryRowContext(ctx, "SELECT json_extract(report,'$.base_commit') FROM checkpoints WHERE session_id=? ORDER BY event_id DESC LIMIT 1", id).Scan(&saved)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if saved != *base {
		return rpc.ErrSourceConflict
	}
	return nil
}
