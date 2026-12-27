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
	result := PlanRecommendation{Revision: view.Revision}
	switch {
	case view.finished:
		result.Action = "finished"
	case err == rpc.ErrPlanNotFound:
		result.Action = "import"
	case view.Approval == "pending":
		result.Action = "approve"
	case view.Approval == "rejected":
		result.Action = "correct"
		result.Reason = view.reason
	default:
		result.Action = "continue"
	}
	return result, nil
}
