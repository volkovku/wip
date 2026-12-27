package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

type Project struct {
	ID       string
	Sessions []SessionSummary
}

type SessionSummary struct {
	ID, Issue, Branch, State, Activity string
}

// Projects reads all groups from one SQLite statement, closing the snapshot
// before the caller starts rendering.
func Projects(ctx context.Context, db *sql.DB) ([]Project, error) {
	rows, err := db.QueryContext(ctx, `SELECT project_id, session_id, issue_value, branch,
 CASE WHEN finished_at IS NOT NULL THEN 'Finished'
      WHEN EXISTS (SELECT 1 FROM session_pauses p WHERE p.session_id = s.session_id) THEN 'Paused'
      ELSE 'Open' END, last_activity_at
 FROM sessions s ORDER BY project_id, last_activity_at DESC, session_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []Project
	for rows.Next() {
		var project, issue string
		var session SessionSummary
		var activity int64
		if err := rows.Scan(&project, &session.ID, &issue, &session.Branch, &session.State, &activity); err != nil {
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
