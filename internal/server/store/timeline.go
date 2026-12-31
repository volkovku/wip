package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func (s *Session) readDetails(ctx context.Context, tx *sql.Tx, taskIndex map[int64]int) error {
	id := s.Status.SessionID
	revisions, err := tx.QueryContext(ctx, "SELECT revision FROM plans WHERE session_id=? ORDER BY revision DESC", id)
	if err != nil {
		return err
	}
	defer revisions.Close()
	for revisions.Next() {
		var n int64
		if err := revisions.Scan(&n); err != nil {
			return err
		}
		s.Revisions = append(s.Revisions, n)
	}
	if err := revisions.Err(); err != nil {
		return err
	}
	handoffs, err := tx.QueryContext(ctx, `SELECT task_id, json_object('reporter',reporter,'done',json(done),'remaining',json(remaining),'decisions',json(decisions),'uncertainties',json(uncertainties))
 FROM task_handoffs h WHERE session_id=? AND handoff_id=(SELECT max(handoff_id) FROM task_handoffs WHERE session_id=h.session_id AND task_id=h.task_id)`, id)
	if err != nil {
		return err
	}
	defer handoffs.Close()
	for handoffs.Next() {
		var task int64
		var report string
		if err := handoffs.Scan(&task, &report); err != nil {
			return err
		}
		if i, ok := taskIndex[task]; ok {
			if err := json.Unmarshal([]byte(report), &s.Tasks[i].Handoff); err != nil {
				return err
			}
		}
	}
	return handoffs.Err()
}

func (s *Session) readTaskIDs(ctx context.Context, tx *sql.Tx) error {
	id := s.Status.SessionID
	taskQuery := `SELECT task_id FROM tasks WHERE session_id=?1
 UNION SELECT task_id FROM events WHERE session_id=?1 AND task_id IS NOT NULL
 UNION SELECT task_id FROM steps WHERE session_id=?1 AND task_id IS NOT NULL
 UNION SELECT task_id FROM command_invocations WHERE session_id=?1 AND task_id IS NOT NULL
 UNION SELECT ?2 WHERE ?2 IS NOT NULL ORDER BY task_id`
	tasks, err := tx.QueryContext(ctx, taskQuery, id, s.Filter)
	if err != nil {
		return err
	}
	defer tasks.Close()
	for tasks.Next() {
		var n int64
		if err := tasks.Scan(&n); err != nil {
			return err
		}
		s.TaskIDs = append(s.TaskIDs, n)
	}
	return tasks.Err()
}

func readEvents(ctx context.Context, tx *sql.Tx, id string, filter *int64) ([]Event, error) {
	return readTimeline(ctx, tx, id, filter, false)
}

func readTimeline(ctx context.Context, tx *sql.Tx, id string, filter *int64, export bool) ([]Event, error) {
	return readEventRange(ctx, tx, id, filter, export, 1, math.MaxInt64)
}

func readEventRange(ctx context.Context, tx *sql.Tx, id string, filter *int64, export bool, first, last int64) ([]Event, error) {
	events, err := tx.QueryContext(ctx, `SELECT e.event_id, e.invocation_id, e.task_id, e.step_id, e.revision, coalesce(e.actor_id,''), coalesce(e.reason,''), e.kind, e.recorded_at,
 CASE WHEN e.kind='step-finished' THEN s.outcome ELSE '' END, coalesce(e.kind='step-finished' AND s.finish_observed,0),
 CASE WHEN h.handoff_id IS NOT NULL THEN json_object('reporter',h.reporter,'done',json(h.done),'remaining',json(h.remaining),'decisions',json(h.decisions),'uncertainties',json(h.uncertainties)) END, c.report, r.report, cp.report, coalesce(e.text,''), a.report
 FROM events e LEFT JOIN steps s USING(session_id,step_id)
 LEFT JOIN task_handoffs h ON h.handoff_id=e.handoff_id AND h.session_id=e.session_id AND h.task_id=e.task_id
 LEFT JOIN check_reports c ON c.event_id=e.event_id AND c.session_id=e.session_id
 LEFT JOIN checkpoints cp ON cp.event_id=e.event_id AND cp.session_id=e.session_id
 LEFT JOIN session_reviews r ON r.event_id=e.event_id AND r.session_id=e.session_id
 LEFT JOIN review_activity a ON a.event_id=e.event_id
 WHERE e.session_id=? AND e.event_id BETWEEN ? AND ? AND (? IS NULL OR e.task_id=?) AND (NOT ? OR e.kind IN ('decision-added','task-check','session-verify','task-review','session-review','correction-add','correction-check') OR e.kind='checkpoint-set' AND e.event_id=(SELECT max(event_id) FROM checkpoints WHERE session_id=e.session_id)) ORDER BY e.event_id`, id, first, last, filter, filter, export)
	if err != nil {
		return nil, err
	}
	defer events.Close()
	timeline := []Event{}
	var size rpc.ExportBudget
	for events.Next() {
		var event Event
		var at int64
		var raw, check, review, checkpoint, activity []byte
		if err := events.Scan(&event.ID, &event.InvocationID, &event.TaskID, &event.StepID, &event.Revision, &event.Actor, &event.Reason, &event.Kind, &at, &event.Outcome, &event.Observed, &raw, &check, &review, &checkpoint, &event.Text, &activity); err != nil {
			return nil, err
		}

		if event.Kind == "plan-answered" {
			if err := json.Unmarshal([]byte(event.Text), &event.Answers); err != nil {
				return nil, err
			}
			event.Text = ""
		}
		if raw != nil {
			event.Report, err = rpc.ParseHandoff(raw)
			if err != nil {
				return nil, err
			}
		}
		if checkpoint != nil {
			event.Checkpoint, err = rpc.DecodeCheckpointReport(checkpoint)
			if err != nil {
				return nil, err
			}
		}
		if activity != nil {
			switch event.Kind {
			case "testing-task-added":
				if err := json.Unmarshal(activity, &event.Testing); err != nil {
					return nil, err
				}
			case "task-review":
				report, err := rpc.ParseTaskReview(activity)
				if err != nil {
					return nil, err
				}
				event.TaskReview = &report
			case "correction-add":
				report, err := rpc.ParseCorrectionBatch(activity)
				if err != nil {
					return nil, err
				}
				event.CorrectionBatch = &report
			case "correction-check":
				report, err := rpc.ParseCorrectionCheck(activity)
				if err != nil {
					return nil, err
				}
				event.CorrectionCheck = &report
			}
		}
		if review != nil {
			event.Review, err = rpc.ParseReview(review)
			if err != nil {
				return nil, err
			}
		}
		if check != nil {
			report, err := rpc.ParseCheck(check)
			if err != nil {
				return nil, err
			}
			event.CheckReport = &report
		}
		if export {
			if err := size.Add(exportEntry(event)); err != nil {
				return nil, err
			}
		}
		event.Time = time.UnixMicro(at).UTC().Format(time.RFC3339Nano)
		timeline = append(timeline, event)
	}
	return timeline, events.Err()
}
