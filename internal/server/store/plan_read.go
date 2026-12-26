package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func ReadPlan(db *sql.DB) rpc.PlanReader {
	return func(ctx context.Context, selector rpc.PlanSelector) (rpc.PlanRevision, string, string, error) {
		revision := rpc.PlanRevision{StartResult: rpc.StartResult{SessionID: selector.SessionID}, Approval: "pending"}
		var body sql.NullString
		var number sql.NullInt64
		err := db.QueryRowContext(ctx, `SELECT s.project_id,p.revision,p.definition FROM sessions s
 LEFT JOIN plans p ON p.session_id=s.session_id AND (? IS NULL OR p.revision=?)
 WHERE s.session_id=? ORDER BY p.revision DESC LIMIT 1`, selector.Revision, selector.Revision, selector.SessionID).Scan(&revision.ProjectID, &number, &body)
		if err == sql.ErrNoRows {
			return revision, "", "", rpc.ErrSessionNotFound
		}
		if err != nil {
			return revision, "", "", err
		}
		if !number.Valid {
			if selector.Revision != nil {
				return revision, "", "", rpc.ErrRevisionNotFound
			}
			return revision, "", "", rpc.ErrPlanNotFound
		}
		revision.Revision = number.Int64
		var def plan.Definition
		if err := json.Unmarshal([]byte(body.String), &def); err != nil {
			return revision, "", "", err
		}
		markdown, html, err := def.Render(revision)
		return revision, markdown, html, err
	}
}
