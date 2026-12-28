package store

import (
	"context"
	"database/sql"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
)

// CurrentSource uses only reported pairs. Older reports without both identifiers
// remain readable but cannot replace an identified snapshot.
func CurrentSource(ctx context.Context, tx *sql.Tx, id string, revision int64) (*rpc.Source, error) {
	source, _, err := sourceRun(ctx, tx, id, revision, nil)
	return source, err
}

// Keep the boundary of the current run so an A → B → A sequence cannot
// resurrect a check or approval from the first A. Keep late checks in the
// event history, even if a later checkpoint returns to the same source.
func sourceRun(ctx context.Context, tx *sql.Tx, id string, revision int64, excluded map[int64]bool) (*rpc.Source, int64, error) {
	// A verified checkpoint fixes the source for this revision. Without one,
	// a successful correction fixes it only until the reviewer answers.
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
 ),
 reports AS (
 SELECT event_id,report FROM check_reports WHERE session_id=?1 AND revision=?2 AND task_id IS NULL
 UNION ALL
 SELECT event_id,report FROM session_reviews WHERE session_id=?1 AND revision=?2
 )
 SELECT event_id,coalesce(base,''),digest,excluded,`+reviewTasksExistSQL+` FROM (
 SELECT event_id,json_extract(report,'$.source_revision') AS base,json_extract(report,'$.source_digest') AS digest,
 EXISTS (
 SELECT 1 FROM anchors a WHERE a.event_id=(SELECT max(event_id) FROM anchors WHERE event_id<reports.event_id)
 AND (a.base<>json_extract(reports.report,'$.source_revision') OR a.digest<>json_extract(reports.report,'$.source_digest'))
 AND (EXISTS (SELECT 1 FROM checkpoints p WHERE p.session_id=?1 AND p.revision=?2 AND p.event_id<reports.event_id
 AND trim(json_extract(p.report,'$.verified_digest'))<>'')
 OR EXISTS (SELECT 1 FROM corrections c WHERE c.event_id<reports.event_id AND (c.until_event IS NULL OR c.until_event>reports.event_id)))
 ) AS excluded
 FROM reports
 UNION ALL
 SELECT event_id,base,digest,0 FROM anchors
 ) WHERE trim(digest)<>'' AND (excluded OR trim(base)<>'') ORDER BY event_id DESC`, id, revision)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var current *rpc.Source
	for rows.Next() {
		var event int64
		var source rpc.Source
		var late, marked bool
		if err := rows.Scan(&event, &source.Revision, &source.Digest, &late, &marked); err != nil {
			return nil, 0, err
		}
		// SQLite trim strips plain spaces only. Match the review parser for
		// marked rounds before treating a different digest as a late report.
		if marked && strings.TrimSpace(source.Digest) == "" {
			continue
		}
		// A conflicting digest identifies a late report even without a base.
		// Only complete pairs can reach source selection below.
		if late {
			if excluded != nil {
				excluded[event] = true
			}
			continue
		}
		if marked && strings.TrimSpace(source.Revision) == "" {
			continue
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
