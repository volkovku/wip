package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

// The append-only event is the durable answer set. The same writer lock used
// by plan edits and approval covers both the revision check and the event.
func SubmitAnswers(ctx context.Context, db *sql.DB, session string, revision int64, tag string, answers []rpc.Answer) error {
	_, err := transition(ctx, db, time.Now, time.Now(), nil, session, "plan-answers", "plan-answered", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
		current, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: session})
		if err != nil {
			return nil, err
		}
		view := plan.View{PlanRevision: current.PlanRevision, Reason: current.reason}
		if current.Revision != revision || current.Approval != "pending" || !current.questions || len(current.answers) > 0 || view.DecisionTag() != tag {
			return nil, rpc.ErrStaleRevision
		}
		var def plan.Definition
		if err := json.Unmarshal([]byte(current.definition), &def); err != nil {
			return nil, err
		}
		ordered, err := bindAnswers(def.Questions, answers)
		if err != nil {
			return nil, err
		}
		raw, err := json.Marshal(ordered)
		if err != nil {
			return nil, err
		}
		text, actor := string(raw), "dashboard"
		scope.actor = &actor
		scope.revision = &revision
		scope.text = &text
		return current.PlanRevision, nil
	})
	return err
}

func bindAnswers(questions []rpc.Question, answers []rpc.Answer) ([]rpc.Answer, error) {
	if len(answers) != len(questions) || len(answers) == 0 {
		return nil, rpc.ErrInvalidPlan
	}
	byID := make(map[int64]rpc.Answer, len(answers))
	for _, answer := range answers {
		byID[answer.QuestionID] = answer
	}
	ordered := make([]rpc.Answer, len(questions))
	for i, q := range questions {
		a, ok := byID[q.ID]
		if !ok || a.Label != "" || a.OptionID < 0 || a.OptionID > len(q.Options) {
			return nil, rpc.ErrInvalidPlan
		}
		if a.OptionID == 0 {
			if !rpc.ValidAnswerText(a.Text) {
				return nil, rpc.ErrInvalidPlan
			}
		} else {
			if a.Text != "" {
				return nil, rpc.ErrInvalidPlan
			}
			a.Label = q.Options[a.OptionID-1].Label
		}
		ordered[i] = a
	}
	return ordered, nil
}
