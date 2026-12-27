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
	definition  string
	reason      string
	finished    bool
	paused      bool
	pauseReason string
}

type planQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Read the definition and its last decision in one SQLite snapshot. Event IDs
// order decisions even when the clock repeats or moves backwards.
func loadPlan(ctx context.Context, db planQuery, selector rpc.PlanSelector) (planView, error) {
	view := planView{}
	view.SessionID = selector.SessionID
	var number sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT s.project_id,s.finished_at IS NOT NULL,pause.session_id IS NOT NULL,coalesce(pause.reason,''),p.revision,coalesce(p.definition,''),
 coalesce(substr(e.kind,6),'pending'),coalesce(e.reason,'')
 FROM sessions s
 LEFT JOIN session_pauses pause ON pause.session_id=s.session_id
 LEFT JOIN plans p ON p.session_id=s.session_id AND (? IS NULL OR p.revision=?)
 LEFT JOIN events e ON e.event_id=(SELECT event_id FROM events WHERE session_id=p.session_id AND revision=p.revision
 AND kind IN ('plan-approved','plan-rejected') ORDER BY event_id DESC LIMIT 1)
 WHERE s.session_id=? ORDER BY p.revision DESC LIMIT 1`, selector.Revision, selector.Revision, selector.SessionID).Scan(&view.ProjectID, &view.finished, &view.paused, &view.pauseReason, &number, &view.definition, &view.Approval, &view.reason)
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
	return view, nil
}

func ReadPlan(db *sql.DB) rpc.PlanReader {
	return func(ctx context.Context, selector rpc.PlanSelector) (rpc.PlanRevision, string, string, error) {
		view, err := loadPlan(ctx, db, selector)
		if err != nil {
			return view.PlanRevision, "", "", err
		}
		var def plan.Definition
		if err := json.Unmarshal([]byte(view.definition), &def); err != nil {
			return view.PlanRevision, "", "", err
		}
		if err := loadDependencies(ctx, db, view.SessionID, view.Revision, &def); err != nil {
			return view.PlanRevision, "", "", err
		}
		markdown, html, err := def.Render(view.PlanRevision, view.reason)
		return view.PlanRevision, markdown, html, err
	}
}
