package store

import (
	"context"
	"database/sql"

	"github.com/volkovku/wip/internal/rpc"
)

// A one-byte name and single-digit IDs give the smallest possible entry.
// Ignore separators and enclosing fields to bound candidates conservatively.
const minNamedStepBytes = len(`{"step_id":1,"name":"x","task_id":1,"state":"open"}`)
const maxNamedStepCandidates = rpc.ContextViewLimit / minNamedStepBytes

// Only ordinary starts lack an actor. A claim also has a paired task-started
// event. Review and delivery starts carry actors, and report steps have no
// step-started event. Finish order comes from history, not the step clock.
func namedSteps(ctx context.Context, tx *sql.Tx, session string) (*rpc.ContextNamedSteps, map[string]int, error) {
	rows, err := tx.QueryContext(ctx, `
WITH ordinary AS (
 SELECT s.step_id, s.task_id, s.outcome,
        count(*) OVER (PARTITION BY s.outcome IS NULL) AS total,
        row_number() OVER (PARTITION BY s.outcome IS NULL ORDER BY f.event_id DESC, s.step_id DESC) AS position
 FROM steps s
 JOIN events e ON e.session_id=s.session_id AND e.step_id=s.step_id AND e.kind='step-started'
 LEFT JOIN events f ON f.session_id=s.session_id AND f.step_id=s.step_id AND f.kind='step-finished'
 WHERE s.session_id=? AND e.actor_id IS NULL
 AND NOT EXISTS (SELECT 1 FROM events c WHERE c.session_id=e.session_id AND c.invocation_id=e.invocation_id AND c.kind='task-started')
)
SELECT o.step_id, o.task_id, coalesce(o.outcome,''), o.total, o.position,
       CASE WHEN length(CAST(s.name AS BLOB)) <= ? THEN s.name ELSE '' END
FROM ordinary o JOIN steps s ON s.step_id=o.step_id
WHERE o.position <= ?
ORDER BY o.outcome IS NULL DESC, o.position`, session, rpc.ContextViewLimit, maxNamedStepCandidates)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	result := &rpc.ContextNamedSteps{Open: []rpc.ContextNamedStep{}, Recent: []rpc.ContextNamedStep{}}
	counts := map[string]int{}
	for rows.Next() {
		var step rpc.ContextNamedStep
		var total, position int
		if err := rows.Scan(&step.StepID, &step.TaskID, &step.Outcome, &total, &position, &step.Name); err != nil {
			return nil, nil, err
		}
		key, list := "named_steps.open", &result.Open
		step.State = "open"
		if step.Outcome != "" {
			key, list = "named_steps.recent", &result.Recent
			step.State = "finished"
		}
		counts[key] = total
		if step.Name != "" && len(*list)+1 == position {
			*list = append(*list, step)
		}
	}
	return result, counts, rows.Err()
}
