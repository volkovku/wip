package store

import (
	"context"
	"database/sql"

	"github.com/volkovku/wip/internal/rpc"
)

type PlanRecommendation struct {
	Action   string
	Revision int64
	Reason   string
}

func RecommendPlan(ctx context.Context, db *sql.DB, session string) (PlanRecommendation, error) {
	view, err := loadPlan(ctx, db, rpc.PlanSelector{SessionID: session})
	if err != nil && err != rpc.ErrPlanNotFound {
		return PlanRecommendation{}, err
	}
	return planAction(view), nil
}

func (view planView) questionState() string {
	if view.Approval != "pending" || !view.questions {
		return ""
	}
	if len(view.answers) > 0 {
		return "revise"
	}
	return "answer"
}

func planAction(view planView) PlanRecommendation {
	result := PlanRecommendation{Revision: view.Revision}
	switch {
	case view.finished:
		result.Action = "finished"
	case view.paused:
		result.Action = "session-resume"
		result.Reason = view.pauseReason
	case view.Revision == 0:
		result.Action = "import"
	case view.questionState() != "":
		result.Action = view.questionState()
	case view.Approval == "pending":
		result.Action = "approve"
	case view.Approval == "rejected":
		result.Action = "correct"
		result.Reason = view.reason
	default:
		result.Action = "continue"
	}
	return result
}
