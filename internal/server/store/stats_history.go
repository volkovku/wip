package store

import (
	"context"
	"database/sql"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

type statsEvent struct {
	criterion      int64
	testingAttempt int64
	start, end     sql.NullInt64
	base           sql.NullString
	digest         string
	lateDigest     string
	checkpoint     rpc.Source
	rpc.StatsDetail
	at, invocation, activeRevision   int64
	name                             string
	claim, blocker, questions, draft bool
	findings                         int
}

type statsHistory struct {
	events []statsEvent
	byID   map[int64]*statsEvent
}

// Select only the identifiers, timestamps and classifications needed for
// statistics. Free text and report bodies stay in the history views.
func readStatsHistory(ctx context.Context, tx *sql.Tx, id string) (*statsHistory, error) {
	rows, err := tx.QueryContext(ctx, `
 SELECT e.event_id,e.kind,e.recorded_at,e.invocation_id,coalesce(e.revision,0),coalesce(e.task_id,0),
        coalesce(e.step_id,0),coalesce(e.actor_id,''),coalesce(c.name_key,s.name,''),
        s.started_at,s.finished_at,coalesce(s.finish_observed,0),
        coalesce(json_extract(c.report,'$.outcome'),json_extract(a.report,'$.decision'),json_extract(a.report,'$.outcome'),json_extract(r.report,'$.decision'),s.outcome,''),
        coalesce(json_extract(a.report,'$.review_id'),json_extract(a.report,'$.request_id'),0),
        coalesce(json_extract(a.report,'$.finding'),0),coalesce(json_extract(a.report,'$.round'),0),
        coalesce(json_extract(c.report,'$.testing_step_id'),0),
        coalesce(json_extract(c.report,'$.criterion_id'),0),
        coalesce(json_extract(cp.report,'$.base_commit'),''),coalesce(json_extract(cp.report,'$.verified_digest'),''),
        coalesce(json_array_length(a.report,'$.findings'),json_array_length(r.report,'$.findings'),0),
        coalesce(json_extract(c.report,'$.source_revision'),json_extract(a.report,'$.source_revision'),json_extract(r.report,'$.source_revision')),
        coalesce(json_extract(c.report,'$.source_digest'),json_extract(a.report,'$.source_digest'),json_extract(r.report,'$.source_digest'),''),
        coalesce(json_extract(cp.report,'$.blocker'),'')<>'',
        coalesce(json_array_length(p.definition,'$.Questions'),0)>0,d.revision IS NOT NULL,
        coalesce(json_extract(a.report,'$.summary'),'')
 FROM events e
 LEFT JOIN steps s USING(session_id,step_id)
 LEFT JOIN review_activity a USING(event_id)
 LEFT JOIN session_reviews r USING(event_id)
 LEFT JOIN check_reports c USING(event_id)
 LEFT JOIN checkpoints cp USING(event_id)
 LEFT JOIN plans p ON p.session_id=e.session_id AND p.revision=e.revision AND e.kind NOT IN ('step-started','step-finished','task-started','task-check','session-verify','task-review','session-review','correction-check')
 LEFT JOIN plan_drafts d ON d.session_id=e.session_id AND d.revision=e.revision
 WHERE e.session_id=? AND e.kind NOT IN ('comment-added','decision-added','task-handoff')
 ORDER BY e.event_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	h := &statsHistory{byID: map[int64]*statsEvent{}}
	for rows.Next() {
		var e statsEvent
		var source rpc.Source
		var summary string
		if err := rows.Scan(&e.EventID, &e.Kind, &e.at, &e.invocation, &e.Revision, &e.TaskID, &e.StepID, &e.Actor, &e.name,
			&e.start, &e.end, &e.ObservedEnd, &e.Outcome, &e.ReviewID, &e.Finding, &e.Round, &e.TestingStepID, &e.criterion, &e.checkpoint.Revision, &e.checkpoint.Digest, &e.findings,
			&e.base, &source.Digest, &e.blocker, &e.questions, &e.draft, &summary); err != nil {
			return nil, err
		}
		e.RecordedAt = statsStamp(e.at)
		if e.start.Valid {
			e.StartedAt = statsStamp(e.start.Int64)
		}
		if e.end.Valid {
			e.FinishedAt = statsStamp(e.end.Int64)
		}
		source.Revision = e.base.String
		e.digest = source.Digest
		if strings.TrimSpace(source.Revision) != "" && strings.TrimSpace(source.Digest) != "" {
			e.Source = &source
		}
		if e.Kind == "delivery-task-added" {
			e.name = summary
		}
		h.events = append(h.events, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range h.events {
		e := &h.events[i]
		h.byID[e.EventID] = e
	}
	if err := h.classify(ctx, tx, id); err != nil {
		return nil, err
	}
	return h, nil
}

func statsStamp(at int64) string {
	return time.UnixMicro(at).UTC().Format(time.RFC3339Nano)
}

type statsScope struct{ revision, task int64 }

var plannedRound = regexp.MustCompile(`^(Final testing|Full review|Early review) #([1-9][0-9]*)$`)

func roundStage(title string) (string, int64) {
	match := plannedRound.FindStringSubmatch(title)
	if match == nil {
		return "", 0
	}
	round, err := strconv.ParseInt(match[2], 10, 64)
	if err != nil {
		return "", 0
	}
	if match[1] == "Final testing" {
		return "full_verification", round
	}
	return "independent_review", round
}

func (h *statsHistory) classify(ctx context.Context, tx *sql.Tx, id string) error {
	rows, err := tx.QueryContext(ctx, `SELECT p.revision,json_extract(t.value,'$.ID'),json_extract(t.value,'$.Summary')
 FROM plans p,json_each(p.definition,'$.Tasks') t WHERE p.session_id=?`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	titles := map[statsScope]string{}
	for rows.Next() {
		var key statsScope
		var title string
		if err := rows.Scan(&key.revision, &key.task, &title); err != nil {
			return err
		}
		titles[key] = title
	}
	if err := rows.Err(); err != nil {
		return err
	}
	markers := map[statsScope]*statsEvent{}
	claims := map[int64]int64{}
	starts := map[int64]*statsEvent{}
	finishes := map[int64]*statsEvent{}
	var activeRevision int64
	for i := range h.events {
		e := &h.events[i]
		if e.Kind == "plan-approved" || !e.draft && e.Revision > activeRevision {
			activeRevision = e.Revision
		}
		e.activeRevision = activeRevision
		scope := statsScope{e.Revision, e.TaskID}
		switch e.Kind {
		case "plan-approved":
			for _, attempt := range starts {
				if attempt.Revision != 0 && attempt.Revision < e.Revision && attempt.SupersededBy == 0 && attempt.RegistrationID != 0 {
					attempt.SupersededBy = e.EventID
				}
			}
		case "testing-task-superseded":
			for _, attempt := range starts {
				if attempt.TaskID == e.TaskID && attempt.RegistrationID != 0 {
					attempt.SupersededBy = e.EventID
				}
			}
		case "task-started":
			claims[e.invocation] = e.TaskID
		case "review-task-added", "delivery-task-added", "testing-task-added":
			markers[scope] = e
		case "step-started":
			starts[e.StepID] = e
			e.claim = e.TaskID != 0 && claims[e.invocation] == e.TaskID
			e.Stage = "unclassified"
			if marker := markers[scope]; marker != nil {
				e.RegistrationID = marker.EventID
				if marker.ReviewID != 0 {
					e.ReviewID = marker.ReviewID
				}
				e.Finding = marker.Finding
				e.Round = marker.Round
				switch marker.Kind {
				case "testing-task-added":
					e.Stage = "full_verification"
					e.Source = marker.Source
				case "review-task-added":
					e.Stage = "independent_review"
					if e.Finding != 0 {
						e.Stage = "corrections"
					}
				case "delivery-task-added":
					if marker.name == "Apply changes" {
						e.Stage = "transfer"
					} else if marker.name == "Destination testing" {
						e.Stage = "destination_testing"
					}
					if review := h.byID[e.ReviewID]; review != nil {
						e.Source = review.Source
					}
				}
			} else if e.claim {
				e.Stage, e.Round = roundStage(titles[scope])
				if e.Stage == "" {
					e.Stage = "implementation"
				}
			} else if e.TaskID == 0 {
				if stage, round := roundStage(e.name); stage == "full_verification" {
					e.Stage, e.Round = stage, round
				}
			}
		case "step-finished":
			if attempt := starts[e.StepID]; attempt != nil {
				if e.Outcome == "interrupted" && e.ObservedEnd && attempt.RegistrationID != 0 {
					if trigger := h.interruptionTrigger(i); trigger != 0 && (attempt.SupersededBy == 0 || trigger < attempt.SupersededBy) {
						attempt.SupersededBy = trigger
					}
				}
				attempt.FinishEventID = e.EventID
				finishes[e.invocation] = attempt
			}
		case "task-check", "session-verify":
			if e.Outcome == "invalidated" {
				continue
			}
			e.Stage = "focused_checks"
			if e.Kind == "session-verify" {
				e.Stage = "full_verification"
				if attempt := starts[e.TestingStepID]; attempt != nil && attempt.Revision == e.Revision && attempt.Stage == "full_verification" {
					e.testingAttempt = attempt.EventID
					e.RegistrationID = attempt.RegistrationID
					e.Round = attempt.Round
					e.ReviewID = attempt.ReviewID
				}
			}
		case "task-review", "session-review":
			if e.Outcome == "" {
				continue
			}
			e.Stage = "independent_review"
			if attempt := finishes[e.invocation]; attempt != nil && attempt.Stage == e.Stage {
				attempt.ReportEventID = e.EventID
				if attempt.Source == nil {
					attempt.Source = e.Source
				}
			}
		case "correction-check":
			e.Stage = "corrections"
			if attempt := finishes[e.invocation]; attempt != nil && attempt.Stage == e.Stage && attempt.ReviewID == e.ReviewID && attempt.Finding == e.Finding {
				attempt.ReportEventID = e.EventID
				attempt.Source = e.Source
			}
		}
	}
	return nil
}

// Automatic review interruptions share an invocation with the operation
// that made the round stale. Historical writers can record either order.
func (h *statsHistory) interruptionTrigger(index int) int64 {
	invocation := h.events[index].invocation
	// Each batch item is checked for interruption immediately after its
	// own event. Later items may follow the interruption in the same call.
	if index > 0 {
		if previous := h.events[index-1]; previous.invocation == invocation && previous.Kind == "session-verify" {
			return previous.EventID
		}
	}
	first := index
	for first > 0 && h.events[first-1].invocation == invocation {
		first--
	}
	for i := first; i < len(h.events) && h.events[i].invocation == invocation; i++ {
		switch h.events[i].Kind {
		case "task-reopened", "task-review", "session-verify", "checkpoint-set", "plan-approved", "session-resumed", "plan-discarded", "testing-task-superseded":
			return h.events[i].EventID
		}
	}
	return 0
}
