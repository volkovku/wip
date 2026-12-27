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
	// During a correction window, only the last successful correction or a
	// verified checkpoint can move the source. Keep late checks in history
	// without letting them take effect when the reviewer answers.
	rows, err := tx.QueryContext(ctx, `WITH corrections AS (
 SELECT a.event_id,json_extract(a.report,'$.source_revision') AS base,json_extract(a.report,'$.source_digest') AS digest,
 CASE WHEN a.task_id IS NULL THEN
 (SELECT min(event_id) FROM session_reviews WHERE session_id=?1 AND revision=?2 AND event_id>a.event_id)
 ELSE
 (SELECT min(r.event_id) FROM review_activity r WHERE r.session_id=?1 AND r.revision=?2 AND r.task_id=a.task_id
 AND r.event_id>a.event_id AND json_extract(r.report,'$.decision') IS NOT NULL)
 END AS until_event
 FROM review_activity a JOIN events e USING(event_id)
 WHERE a.session_id=?1 AND a.revision=?2 AND e.kind='correction-check' AND json_extract(a.report,'$.outcome')='passed'
),
 anchors AS (
 SELECT event_id,json_extract(report,'$.base_commit') AS base,json_extract(report,'$.verified_digest') AS digest
 FROM checkpoints WHERE session_id=?1 AND revision=?2 AND trim(json_extract(report,'$.verified_digest'))<>''
 UNION ALL
 SELECT event_id,base,digest FROM corrections
 )
 SELECT event_id,base,digest FROM (
 SELECT event_id,json_extract(report,'$.source_revision') AS base,json_extract(report,'$.source_digest') AS digest
 FROM check_reports WHERE session_id=?1 AND revision=?2 AND task_id IS NULL
 AND NOT EXISTS (
 SELECT 1 FROM anchors a WHERE a.event_id=(SELECT max(event_id) FROM anchors WHERE event_id<check_reports.event_id)
 AND (a.base<>json_extract(check_reports.report,'$.source_revision') OR a.digest<>json_extract(check_reports.report,'$.source_digest'))
 AND EXISTS (SELECT 1 FROM corrections c WHERE c.event_id<check_reports.event_id AND (c.until_event IS NULL OR c.until_event>check_reports.event_id))
 )
 UNION ALL
 SELECT event_id,json_extract(report,'$.source_revision'),json_extract(report,'$.source_digest')
 FROM session_reviews WHERE session_id=?1 AND revision=?2
 UNION ALL
 SELECT event_id,base,digest FROM anchors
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

func checkpointBase(ctx context.Context, tx *sql.Tx, id string) (string, error) {
	var saved string
	err := tx.QueryRowContext(ctx, "SELECT json_extract(report,'$.base_commit') FROM checkpoints WHERE session_id=? ORDER BY event_id DESC LIMIT 1", id).Scan(&saved)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return saved, err
}

func requireBase(ctx context.Context, tx *sql.Tx, id string, base *string) error {
	if base == nil {
		return nil
	}
	saved, err := checkpointBase(ctx, tx, id)
	if err != nil {
		return err
	}
	if saved != "" && saved != *base {
		return rpc.ErrSourceConflict
	}
	return nil
}
