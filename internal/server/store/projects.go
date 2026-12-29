package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

type Project struct {
	ID       string
	Sessions []SessionSummary
}

type SessionSummary struct {
	QuestionState                      string
	ID, Issue, Branch, State, Activity string
	Approval                           string
	Revision, ActiveRevision           int64
	WorkTime                           plan.WorkTime
}

// Projects reads all groups from one SQLite statement, closing the snapshot
// before the caller starts rendering.
func Projects(ctx context.Context, db *sql.DB) ([]Project, error) {
	return readProjects(ctx, db, "0, 0, '', '',", "")
}

// DashboardProjects includes the latest proposal without loading plan bodies.
func DashboardProjects(ctx context.Context, db *sql.DB) ([]Project, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	projects, err := readProjects(ctx, tx, `coalesce(p.revision,0), coalesce(d.base_revision,0), CASE WHEN p.revision IS NULL THEN '' ELSE coalesce(substr(e.kind,6),'pending') END,
 CASE WHEN e.kind IS NOT NULL OR coalesce(json_array_length(p.definition,'$.Questions'),0)=0 THEN ''
 WHEN EXISTS(SELECT 1 FROM events a WHERE a.session_id=p.session_id AND a.revision=p.revision AND a.kind='plan-answered') THEN 'revise' ELSE 'answer' END,`,
		`LEFT JOIN plans p ON p.session_id=s.session_id AND p.revision=(
		SELECT max(p.revision) FROM plans p WHERE p.session_id=s.session_id AND `+currentPlan+`)
		LEFT JOIN plan_drafts d ON d.session_id=p.session_id AND d.revision=p.revision
		`+lastDecision)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for _, project := range projects {
		for i := range project.Sessions {
			session := &project.Sessions[i]
			if session.State != "Finished" && (session.State != "Open" || session.Approval != "approved") {
				continue
			}
			clocks, err := readTaskClocks(ctx, tx, session.ID)
			if err != nil {
				return nil, err
			}
			session.WorkTime = clocks.workTime(now, session.State == "Finished")
		}
	}
	return projects, nil
}

func readProjects(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, columns, joins string) ([]Project, error) {
	rows, err := db.QueryContext(ctx, `SELECT s.project_id, s.session_id, issue_value, branch, `+columns+`
 CASE WHEN finished_at IS NOT NULL THEN 'Finished'
      WHEN EXISTS (SELECT 1 FROM session_pauses p WHERE p.session_id = s.session_id) THEN 'Paused'
      ELSE 'Open' END, last_activity_at
 FROM sessions s `+joins+` ORDER BY s.project_id, last_activity_at DESC, s.session_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []Project
	for rows.Next() {
		var project, issue string
		var session SessionSummary
		var activity int64
		if err := rows.Scan(&project, &session.ID, &issue, &session.Branch, &session.Revision, &session.ActiveRevision, &session.Approval, &session.QuestionState, &session.State, &activity); err != nil {
			return nil, err
		}
		session.Issue = rpc.Goal(issue)
		session.Activity = time.UnixMicro(activity).UTC().Format(time.RFC3339Nano)
		if len(projects) == 0 || projects[len(projects)-1].ID != project {
			projects = append(projects, Project{ID: project})
		}
		group := &projects[len(projects)-1]
		group.Sessions = append(group.Sessions, session)
	}
	return projects, rows.Err()
}

func (s SessionSummary) ApprovalTag() string {
	if s.Approval != "pending" || s.QuestionState != "" || s.State == "Finished" {
		return ""
	}
	view := plan.View{PlanRevision: rpc.PlanRevision{
		StartResult: rpc.StartResult{SessionID: s.ID},
		Revision:    s.Revision, ActiveRevision: s.ActiveRevision, Approval: s.Approval,
	}}
	return view.DecisionTag()
}

func ProjectList(db *sql.DB) func(context.Context) ([]rpc.ProjectSummary, error) {
	return func(ctx context.Context) ([]rpc.ProjectSummary, error) {
		groups, err := Projects(ctx, db)
		if err != nil {
			return nil, err
		}
		result := make([]rpc.ProjectSummary, 0, len(groups))
		for _, group := range groups {
			result = append(result, rpc.ProjectSummary{ProjectID: group.ID, Sessions: len(group.Sessions)})
		}
		return result, nil
	}
}

func SessionList(db *sql.DB) func(context.Context, string) ([]rpc.SessionSummary, error) {
	return func(ctx context.Context, project string) ([]rpc.SessionSummary, error) {
		groups, err := Projects(ctx, db)
		if err != nil {
			return nil, err
		}
		result := []rpc.SessionSummary{}
		for _, group := range groups {
			if project != "" && group.ID != project {
				continue
			}
			for _, session := range group.Sessions {
				result = append(result, rpc.SessionSummary{StartResult: rpc.StartResult{ProjectID: group.ID, SessionID: session.ID}, State: strings.ToLower(session.State), Issue: session.Issue})
			}
		}
		return result, nil
	}
}
