package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

type planView struct {
	rpc.PlanRevision
	wasDraft    bool
	questions   bool
	answers     []rpc.Answer
	definition  string
	reason      string
	finished    bool
	paused      bool
	pauseReason string
}

type planQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// A discarded draft removes the whole branch back to its approved base.
const currentPlan = `NOT EXISTS (
 SELECT 1 FROM events discarded JOIN plan_drafts branch USING(session_id,revision)
 WHERE discarded.session_id=p.session_id AND discarded.kind='plan-discarded'
 AND p.revision>branch.base_revision AND p.revision<=discarded.revision
 )`

const lastDecision = `LEFT JOIN events e ON e.event_id=(SELECT event_id FROM events WHERE session_id=p.session_id AND revision=p.revision
 AND kind IN ('plan-approved','plan-rejected','plan-discarded') ORDER BY event_id DESC LIMIT 1)`

// Read the definition and its last decision in one SQLite snapshot. Event IDs
// order decisions even when the clock repeats or moves backwards.
func loadPlan(ctx context.Context, db planQuery, selector rpc.PlanSelector) (planView, error) {
	view := planView{}
	view.SessionID = selector.SessionID
	var number sql.NullInt64
	var answers []byte
	err := db.QueryRowContext(ctx, `SELECT s.project_id,s.finished_at IS NOT NULL,pause.session_id IS NOT NULL,coalesce(pause.reason,''),p.revision,coalesce(p.definition,''),
 coalesce(substr(e.kind,6),'pending'),coalesce(e.reason,''),coalesce(d.base_revision,0),coalesce(json_array_length(p.definition,'$.Questions'),0)>0,
 (SELECT text FROM events WHERE session_id=p.session_id AND revision=p.revision AND kind='plan-answered')
 FROM sessions s
 LEFT JOIN session_pauses pause ON pause.session_id=s.session_id
 LEFT JOIN plans p ON p.session_id=s.session_id AND (? IS NULL OR p.revision=?)
 LEFT JOIN plan_drafts d ON d.session_id=p.session_id AND d.revision=p.revision
 `+lastDecision+`
 WHERE s.session_id=? AND (? IS NOT NULL OR `+currentPlan+`)
 ORDER BY p.revision DESC LIMIT 1`, selector.Revision, selector.Revision, selector.SessionID, selector.Revision).Scan(&view.ProjectID, &view.finished, &view.paused, &view.pauseReason, &number, &view.definition, &view.Approval, &view.reason, &view.ActiveRevision, &view.questions, &answers)
	if err == sql.ErrNoRows {
		return view, rpc.ErrSessionNotFound
	}
	if err != nil {
		return view, err
	}
	if !number.Valid {
		if selector.Revision != nil {
			return view, rpc.ErrRevisionNotFound
		}
		return view, rpc.ErrPlanNotFound
	}
	view.Revision = number.Int64
	if answers != nil {
		if err := json.Unmarshal(answers, &view.answers); err != nil {
			return view, err
		}
	}
	view.wasDraft = view.ActiveRevision != 0
	if view.Approval == "approved" {
		view.ActiveRevision = 0
	}
	return view, nil
}

func loadWorkflowPlan(ctx context.Context, tx *sql.Tx, session string) (planView, *rpc.PlanDraft, error) {
	view, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: session})
	if err != nil || view.ActiveRevision == 0 {
		return view, nil, err
	}
	draft := &rpc.PlanDraft{QuestionState: view.questionState(), Revision: view.Revision, Approval: view.Approval, Reason: shortText(view.reason)}
	active, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: session, Revision: &view.ActiveRevision})
	return active, draft, err
}

func ReadPlanView(ctx context.Context, db *sql.DB, selector rpc.PlanSelector) (plan.View, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return plan.View{}, err
	}
	defer tx.Rollback()
	result, err := readPlanView(ctx, tx, selector)
	if err != nil {
		return result, err
	}
	w, err := readWorkflow(ctx, tx, selector.SessionID, 0)
	if err != nil {
		return result, err
	}
	result.Progress, err = taskProgress(ctx, tx, w)
	return result, err
}

type planViewReader interface {
	planQuery
	dependencyReader
}

func readPlanView(ctx context.Context, db planViewReader, selector rpc.PlanSelector) (plan.View, error) {
	view, err := loadPlan(ctx, db, selector)
	result := plan.View{PlanRevision: view.PlanRevision, Reason: view.reason, Answers: view.answers}
	if err != nil {
		return result, err
	}
	if view.Approval == "pending" && !view.finished {
		latest := view
		if selector.Revision != nil {
			latest, err = loadPlan(ctx, db, rpc.PlanSelector{SessionID: selector.SessionID})
			if err != nil {
				return result, err
			}
		}
		result.CanApprove = latest.Revision == view.Revision && !view.questions
		result.CanAnswer = latest.Revision == view.Revision && view.questions && len(view.answers) == 0
	}
	if err := json.Unmarshal([]byte(view.definition), &result.Definition); err != nil {
		return result, err
	}
	err = loadDependencies(ctx, db, view.SessionID, view.Revision, &result.Definition)
	return result, err
}

func ReadPlan(db *sql.DB) rpc.PlanReader {
	return func(ctx context.Context, selector rpc.PlanSelector) (rpc.PlanRevision, string, string, error) {
		view, err := readPlanView(ctx, db, selector)
		if err != nil {
			return view.PlanRevision, "", "", err
		}
		markdown := view.Definition.Markdown(view.PlanRevision)
		html, err := view.HTML(false)
		return view.PlanRevision, markdown, html, err
	}
}
