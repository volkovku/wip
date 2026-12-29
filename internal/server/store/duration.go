package store

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"time"

	"github.com/volkovku/wip/internal/server/plan"
)

// Each boundary adds or removes a step or a blocker. Counting active steps
// rather than summing lengths avoids double counting concurrent checks.
type boundary struct {
	at            int64
	steps, blocks int
}

type workClock struct {
	points   []boundary
	attempt  []workStep
	recorded bool
}

type workStep struct {
	start int64
	end   sql.NullInt64
}

// A named step can outlive task completion. Its remaining lifetime cannot
// count toward the next attempt, even if the task later reopens.
func (clock *workClock) endAttempt(closed *int64, includeRunning bool) {
	for _, step := range clock.attempt {
		if !includeRunning && !step.end.Valid {
			continue
		}
		clock.points = append(clock.points, boundary{at: step.start, steps: 1})
		end := step.end
		if closed != nil && (!end.Valid || end.Int64 > *closed) {
			end = sql.NullInt64{Int64: *closed, Valid: true}
		}
		if end.Valid {
			clock.points = append(clock.points, boundary{at: max(step.start, end.Int64), steps: -1})
		}
	}
	clock.attempt = nil
}

func (clock *workClock) progress(state string, global []boundary, now time.Time) *plan.TaskProgress {
	if !clock.recorded {
		return plan.Progress(state, false, 0, false, now)
	}
	elapsed, last, active := clock.elapsed(global, true)
	running := active && state != "closed" && state != "blocked"
	if running {
		elapsed += max(0, now.UnixMicro()-last)
	}
	return plan.Progress(state, true, elapsed, running, now)
}

// The dashboard includes live steps. Stored delivery totals include only
// completed attempts so repeated reads of the same history stay identical.
func (clock workClock) elapsed(global []boundary, includeRunning bool) (int64, int64, bool) {
	var elapsed int64
	last, running := clock.intervals(global, includeRunning, func(start, end int64) {
		elapsed += end - start
	})
	return elapsed, last, running
}

// Emit each unblocked interval once and return the final boundary and
// whether work continues beyond it.
func (clock workClock) intervals(global []boundary, includeRunning bool, visit func(int64, int64)) (int64, bool) {
	clock.points = slices.Clone(clock.points)
	clock.endAttempt(nil, includeRunning)
	points := append(clock.points, global...)
	slices.SortFunc(points, func(a, b boundary) int { return cmp.Compare(a.at, b.at) })
	var last int64
	var steps, blocks int
	for _, p := range points {
		if steps > 0 && blocks == 0 {
			visit(last, p.at)
		}
		last = p.at
		steps += p.steps
		blocks += p.blocks
	}
	return last, steps > 0 && blocks == 0
}

// Apply task-specific holds before merging. Session pauses and checkpoint
// blockers apply to the union, including steps without a task.
func (c *taskClocks) workTime(now time.Time, finished bool) plan.WorkTime {
	var union workClock
	for _, clock := range c.clocks {
		last, running := clock.intervals(nil, true, func(start, end int64) {
			if start < end {
				union.points = append(union.points, boundary{at: start, steps: 1}, boundary{at: end, steps: -1})
			}
		})
		if running {
			union.points = append(union.points, boundary{at: last, steps: 1})
		}
	}
	elapsed, last, running := union.elapsed(c.global, true)
	if running && !finished {
		elapsed += max(0, now.UnixMicro()-last)
	}
	return plan.Duration(elapsed, running && !finished, now)
}

type taskClocks struct {
	clocks map[int64]*workClock
	global []boundary
	closed map[int64]bool
}

func (c *taskClocks) clock(id int64) *workClock {
	if c.clocks[id] == nil {
		c.clocks[id] = new(workClock)
	}
	return c.clocks[id]
}

// Read all task intervals independently of the selected history tab, filter
// and page. Event IDs delimit attempts even when recorded timestamps tie.
func readTaskClocks(ctx context.Context, tx *sql.Tx, session string) (*taskClocks, error) {
	clocks := &taskClocks{clocks: make(map[int64]*workClock), closed: make(map[int64]bool)}
	// A non-draft revision takes effect on its first event, even before
	// approval. Drafts take effect only at approval. Only a change of
	// effective revision clears the previous checkpoint blocker.
	rows, err := tx.QueryContext(ctx, `
 WITH activated AS (
   SELECT e.revision, min(e.event_id) AS event_id
   FROM events e LEFT JOIN plan_drafts draft USING(session_id,revision)
   WHERE e.session_id=?1 AND e.revision IS NOT NULL AND (draft.revision IS NULL OR e.kind='plan-approved')
   GROUP BY e.revision
 )
 SELECT 'imported-closed', 0, 0, json_extract(task.value,'$.ID'), NULL, NULL, 0, 0, 0, NULL
 FROM plans p, json_each(p.definition,'$.Tasks') task
 WHERE p.session_id=?1 AND p.revision=1 AND json_extract(task.value,'$.ImportedClosed')
 UNION ALL
 SELECT 'revision-activated', e.event_id, e.recorded_at, 0, NULL, NULL,
        coalesce(d.task_id,0),coalesce(d.prerequisite_id,0),0,NULL
 FROM activated JOIN events e USING(event_id)
 LEFT JOIN task_dependencies d ON d.session_id=e.session_id AND d.revision=e.revision
 UNION ALL
 SELECT CASE WHEN json_extract(a.report,'$.decision')='approved' THEN 'review-approved' ELSE 'review-requested' END,
        e.event_id, e.recorded_at, e.task_id, NULL, NULL, 0, 0, 0,
        CASE WHEN json_extract(a.report,'$.risk') IS NOT NULL THEN (
          SELECT json_group_array(json_extract(t.value,'$.ID') ORDER BY t.key)
          FROM plans p, json_each(p.definition,'$.Tasks') t
          WHERE p.session_id=e.session_id AND p.revision=e.revision
        ) END
 FROM events e JOIN review_activity a USING(event_id)
 WHERE e.session_id=?1 AND e.kind='task-review'
 UNION ALL
 SELECT e.kind, e.event_id, e.recorded_at, 0, NULL, NULL, 0, 0, 0, a.report
 FROM events e JOIN review_activity a USING(event_id)
 WHERE e.session_id=?1 AND e.kind='correction-check'
 UNION ALL
 SELECT e.kind, e.event_id, e.recorded_at, coalesce(e.task_id,0), s.started_at, s.finished_at, 0, 0,
        coalesce(json_extract(cp.report,'$.blocker'),'')<>'', NULL
 FROM events e
 LEFT JOIN steps s USING(session_id,step_id)
 LEFT JOIN checkpoints cp ON cp.event_id=e.event_id
 WHERE e.session_id=?1 AND e.kind IN
 ('step-started','task-check','session-verify','task-blocked','task-unblocked','task-completed','task-reopened',
 'session-paused','session-resumed','checkpoint-set')
 ORDER BY 2`, session)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var activation int64
	var held bool
	dependents := map[int64][]int64{}
	hold := func(id, at int64, delta int) {
		c := clocks.clock(id)
		c.points = append(c.points, boundary{at: at, blocks: delta})
	}
	// A pending review blocks all later tasks in that revision, even if a
	// claim predates the request. Replacements and corrections share one hold.
	reviews := map[int64][]int64{}
	releaseReview := func(id, at int64) {
		for _, later := range reviews[id] {
			hold(later, at, -1)
		}
		delete(reviews, id)
	}
	for rows.Next() {
		var kind string
		var event, at, id, dependent, prerequisite int64
		var start, end sql.NullInt64
		var blocker bool
		var details []byte
		if err := rows.Scan(&kind, &event, &at, &id, &start, &end, &dependent, &prerequisite, &blocker, &details); err != nil {
			return nil, err
		}
		switch kind {
		case "imported-closed":
			// Checked items have no completion event in the original import.
			clocks.closed[id] = true
		case "step-started", "task-check", "session-verify":
			if start.Valid {
				c := clocks.clock(id)
				c.recorded = true
				c.attempt = append(c.attempt, workStep{start.Int64, end})
			}
		case "correction-check":
			// Each attempt has reported timestamps but no step. Count it only
			// in session work, including failed attempts and task reviews.
			var interval struct {
				Start time.Time `json:"started_at"`
				End   time.Time `json:"finished_at"`
			}
			if err := json.Unmarshal(details, &interval); err != nil {
				return nil, err
			}
			clock := clocks.clock(0)
			clock.attempt = append(clock.attempt, workStep{interval.Start.UnixMicro(), sql.NullInt64{Int64: interval.End.UnixMicro(), Valid: true}})
		case "session-paused":
			clocks.global = append(clocks.global, boundary{at: at, blocks: 1})
		case "session-resumed":
			clocks.global = append(clocks.global, boundary{at: at, blocks: -1})
		case "task-blocked":
			hold(id, at, 1)
		case "task-unblocked":
			hold(id, at, -1)
		case "review-requested":
			if _, pending := reviews[id]; pending || details == nil {
				continue
			}
			var tasks []int64
			if err := json.Unmarshal(details, &tasks); err != nil {
				return nil, err
			}
			if i := slices.Index(tasks, id); i >= 0 {
				reviews[id] = tasks[i+1:]
				for _, later := range reviews[id] {
					hold(later, at, 1)
				}
			}
		case "review-approved":
			releaseReview(id, at)
		case "task-completed", "task-reopened":
			releaseReview(id, at)
			delta := 1
			if kind == "task-completed" {
				clocks.clock(id).endAttempt(&at, true)
				delta = -1
			}
			clocks.closed[id] = kind == "task-completed"
			for _, dep := range dependents[id] {
				hold(dep, at, delta)
			}
		case "revision-activated":
			// Only an activated revision changes the prerequisite graph.
			if event != activation {
				for task := range reviews {
					releaseReview(task, at)
				}
				for prior, successors := range dependents {
					if !clocks.closed[prior] {
						for _, dep := range successors {
							hold(dep, at, -1)
						}
					}
				}
				clear(dependents)
				activation = event
			}
			if dependent != 0 {
				dependents[prerequisite] = append(dependents[prerequisite], dependent)
				if !clocks.closed[prerequisite] {
					hold(dependent, at, 1)
				}
			}
		}
		if (kind == "checkpoint-set" || kind == "revision-activated") && held != blocker {
			held = blocker
			delta := -1
			if held {
				delta = 1
			}
			clocks.global = append(clocks.global, boundary{at: at, blocks: delta})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return clocks, nil
}

func taskProgress(ctx context.Context, tx *sql.Tx, w workflow) (map[int64]*plan.TaskProgress, error) {
	c := w.clocks
	if c == nil {
		var err error
		c, err = readTaskClocks(ctx, tx, w.view.SessionID)
		if err != nil {
			return nil, err
		}
	}
	return c.progress(w, time.Now()), nil
}

func (c *taskClocks) progress(w workflow, now time.Time) map[int64]*plan.TaskProgress {
	result := make(map[int64]*plan.TaskProgress, len(w.tasks))
	for _, task := range w.tasks {
		result[task.TaskID] = c.clock(task.TaskID).progress(task.Status, c.global, now)
	}
	// A numbered plan can still display a task retired after completion.
	// Keep its final total by stable ID. Each view renders its own task list.
	for id, done := range c.closed {
		if done && result[id] == nil {
			result[id] = c.clock(id).progress("closed", c.global, now)
		}
	}
	return result
}
