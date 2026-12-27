package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func EditPlan(db *sql.DB, now func() time.Time) rpc.PlanEditor {
	return func(ctx context.Context, method string, params rpc.PlanEdit, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, error) {
		command := strings.Replace(method, ".", "-", 1)
		return transition(ctx, db, now, started, id, params.SessionID, command, editEvents[method], func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			scope.invocation = invocation
			view, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: params.SessionID})
			var def plan.Definition
			if err == rpc.ErrPlanNotFound && method == "task.add" {
				var issue string
				if err := tx.QueryRowContext(ctx, "SELECT issue_value FROM sessions WHERE session_id=?", params.SessionID).Scan(&issue); err != nil {
					return nil, err
				}
				def.Goal = rpc.Goal(issue)
				if rpc.ValidateMarkdown(def.Goal) != nil {
					return nil, rpc.ErrInvalidPlan
				}
			} else if err != nil {
				return nil, err
			} else if err := json.Unmarshal([]byte(view.definition), &def); err != nil {
				return nil, err
			}
			var result rpc.EditResult
			switch method {
			case "criterion.add", "criterion.edit", "criterion.delete", "requirement.add", "requirement.edit", "requirement.delete":
				result, err = changeRule(ctx, tx, method, params, &def)
				if err != nil {
					return nil, err
				}
			case "dependency.remove", "dependency.add":
				if !hasTask(def, params.TaskID) || !hasTask(def, params.Requires) {
					return nil, rpc.ErrTaskNotFound
				}
				result.TaskID = params.TaskID
				result.Requires = params.Requires
			case "task.edit", "task.move", "task.delete":
				index := slices.IndexFunc(def.Tasks, func(task plan.Task) bool { return task.ID == params.TaskID })
				if index < 0 {
					return nil, rpc.ErrTaskNotFound
				}
				result.TaskID = params.TaskID
				if method == "task.delete" {
					def.Tasks = slices.Delete(def.Tasks, index, index+1)
					if len(def.Tasks) == 0 {
						def.Tasks = nil
					}
				} else if method == "task.move" {
					if params.Position > int64(len(def.Tasks)) {
						return nil, rpc.ErrInvalidPosition
					}
					task := def.Tasks[index]
					def.Tasks = slices.Delete(def.Tasks, index, index+1)
					def.Tasks = slices.Insert(def.Tasks, int(params.Position-1), task)
				} else {
					if params.Summary != nil {
						def.Tasks[index].Summary = strings.TrimSpace(*params.Summary)
					}
					if params.Details != nil {
						def.Tasks[index].Details = normalizeBody(*params.Details)
					}
				}
			case "task.add":
				var last int64
				if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(task_id),0) FROM tasks WHERE session_id=?", params.SessionID).Scan(&last); err != nil {
					return nil, err
				}
				if last == math.MaxInt64 {
					return nil, rpc.ErrInvalidPlan
				}
				result.TaskID = last + 1
				task := plan.Task{ID: result.TaskID, Summary: strings.TrimSpace(*params.Summary)}
				if params.Details != nil {
					task.Details = normalizeBody(*params.Details)
				}
				def.Tasks = append(def.Tasks, task)
			}
			if err := checkRepresentation(def); err != nil {
				return nil, err
			}
			if result.TaskID > 0 {
				scope.TaskID = &result.TaskID
				if method != "task.delete" {
					scope.editedTasks = []int64{result.TaskID}
				}
			} else if result.RequirementID != 0 {
				for _, task := range def.Tasks {
					scope.editedTasks = append(scope.editedTasks, task.ID)
				}
			}
			result.PlanRevision, err = saveRevision(ctx, tx, scope, view.Revision+1, def)
			if err == nil {
				err = updateDependencies(ctx, tx, method, params, result.Revision)
			}
			return result, err
		})
	}
}

func normalizeBody(text string) string {
	return strings.Trim(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}

func saveRevision(ctx context.Context, tx *sql.Tx, scope *transitionScope, revision int64, definition plan.Definition) (rpc.PlanRevision, error) {
	scope.revision = &revision
	result := rpc.PlanRevision{StartResult: rpc.StartResult{SessionID: scope.SessionID, ProjectID: scope.ProjectID}, Revision: revision, Approval: "pending"}
	if err := definition.CheckSize(result, ""); err != nil {
		return result, err
	}
	body, err := json.Marshal(definition)
	if err != nil {
		return result, err
	}
	if err := updateTasks(ctx, tx, scope.SessionID, string(body)); err != nil {
		return result, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO plans VALUES (?,?,?)", scope.SessionID, revision, string(body))
	return result, err
}

var editEvents = map[string]string{"criterion.add": "criterion-added", "criterion.edit": "criterion-edited", "criterion.delete": "criterion-deleted", "requirement.add": "requirement-added", "requirement.edit": "requirement-edited", "requirement.delete": "requirement-deleted", "dependency.remove": "dependency-removed", "dependency.add": "dependency-added", "task.delete": "task-deleted", "task.add": "task-added", "task.edit": "task-edited", "task.move": "task-moved"}

// A supplied body may contain headings or an unfinished fence. Compare the
// complete export with the intended plan so content cannot silently move.
func checkRepresentation(def plan.Definition) error {
	markdown, _, err := def.Render(rpc.PlanRevision{Revision: 1, Approval: "pending"}, "")
	if err != nil {
		return err
	}
	parsed, err := plan.Parse(markdown)
	if err != nil {
		return rpc.ErrInvalidPlan
	}
	for i := range parsed.Tasks {
		if i < len(def.Tasks) {
			parsed.Tasks[i].ImportedClosed = def.Tasks[i].ImportedClosed
		}
	}
	if !reflect.DeepEqual(parsed, def) {
		return rpc.ErrInvalidPlan
	}
	return nil
}
