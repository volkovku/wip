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
		if params.TestingTask {
			return transition(ctx, db, now, started, id, params.SessionID, command, "testing-task-added", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
				scope.invocation = invocation
				return addTestingTask(ctx, tx, scope, params)
			})
		}
		if params.ReviewTask {
			return transition(ctx, db, now, started, id, params.SessionID, command, "review-task-added", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
				scope.invocation = invocation
				return addReviewTask(ctx, tx, scope, params)
			})
		}
		return transition(ctx, db, now, started, id, params.SessionID, command, editEvents[method], func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			scope.invocation = invocation
			view, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: params.SessionID})
			var def plan.Definition
			switch {
			case err == rpc.ErrPlanNotFound && method == "plan.edit" && params.Goal != nil:
				// An explicit goal starts an empty plan.
			case err == rpc.ErrPlanNotFound && method == "task.add":
				var issue string
				if err := tx.QueryRowContext(ctx, "SELECT issue_value FROM sessions WHERE session_id=?", params.SessionID).Scan(&issue); err != nil {
					return nil, err
				}
				def.Goal = rpc.Goal(issue)
				if rpc.ValidateMarkdown(def.Goal) != nil {
					return nil, rpc.ErrInvalidPlan
				}
			case err != nil:
				return nil, err
			default:
				if err := json.Unmarshal([]byte(view.definition), &def); err != nil {
					return nil, err
				}
			}
			if err := restoreExamples(ctx, tx, params.SessionID, def); err != nil {
				return nil, err
			}
			var result rpc.EditResult
			switch method {
			case "example.edit", "example.delete":
				result, err = changeExample(params, def)
				if err != nil {
					return nil, err
				}
			case "example.add":
				result, err = addExample(ctx, tx, params, &def)
				if err != nil {
					return nil, err
				}
			case "criterion.map":
				if params.Revision != view.Revision {
					return nil, rpc.ErrStaleRevision
				}
				text, err := def.TakeUnmappedItem(params.Item)
				if err != nil {
					return nil, err
				}
				params.Text = &text
				result, err = changeRule(ctx, tx, "criterion.add", params, &def)
				if err != nil {
					return nil, err
				}
			case "criterion.add", "criterion.edit", "criterion.delete", "requirement.add", "requirement.edit", "requirement.delete":
				result, err = changeRule(ctx, tx, method, params, &def)
				if err != nil {
					return nil, err
				}
			case "check.add", "check.edit", "check.delete":
				sections, err := checkScope(&def, params.TaskID)
				if err != nil {
					return nil, err
				}
				if err := plan.ChangeCheck(sections, method, *params.Name, params.NewName); err != nil {
					return nil, err
				}
				result.TaskID = params.TaskID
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
			case "plan.edit":
				if params.Goal != nil {
					def.Goal = strings.TrimSpace(*params.Goal)
				}
				if params.Description != nil {
					def.Context = normalizeBody(*params.Description)
				}
			case "task.add":
				result.TaskID, err = nextTaskID(ctx, tx, params.SessionID)
				if err != nil {
					return nil, err
				}
				if params.Requires != 0 {
					if params.Requires == result.TaskID {
						return nil, rpc.ErrInvalidDependency
					}
					if !hasTask(def, params.Requires) {
						return nil, rpc.ErrTaskNotFound
					}
					result.Requires = params.Requires
					params.TaskID = result.TaskID
				}
				task := plan.Task{ID: result.TaskID, Summary: strings.TrimSpace(*params.Summary)}
				if params.Details != nil {
					task.Details = normalizeBody(*params.Details)
				}
				def.Tasks = append(def.Tasks, task)
			}
			representation := def
			if method == "plan.edit" && params.Description != nil && len(def.Tasks) == 0 {
				// Check that a description cannot swallow the first task heading.
				representation.Tasks = []plan.Task{{ID: 1, Summary: "First task"}}
			}
			if err := checkRepresentation(representation); err != nil {
				return nil, err
			}
			if result.TaskID > 0 {
				scope.TaskID = &result.TaskID
				if method != "task.delete" {
					scope.editedTasks = []int64{result.TaskID}
				}
			} else if result.RequirementID != 0 || strings.HasPrefix(method, "check.") {
				for _, task := range def.Tasks {
					scope.editedTasks = append(scope.editedTasks, task.ID)
				}
			}
			result.PlanRevision, err = saveRevision(ctx, tx, scope, def, method, params)
			return result, err
		})
	}
}

func nextTaskID(ctx context.Context, tx *sql.Tx, session string) (int64, error) {
	var last int64
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(id),0) FROM (
 SELECT task_id AS id FROM tasks WHERE session_id=?1
 UNION ALL SELECT json_extract(item.value,'$.ID') FROM plans,json_each(definition,'$.Tasks') item WHERE session_id=?1)`, session).Scan(&last); err != nil {
		return 0, err
	}
	if last == math.MaxInt64 {
		return 0, rpc.ErrInvalidPlan
	}
	return last + 1, nil
}

func normalizeBody(text string) string {
	return strings.Trim(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}

func saveRevision(ctx context.Context, tx *sql.Tx, scope *transitionScope, definition plan.Definition, method string, params rpc.PlanEdit) (rpc.PlanRevision, error) {
	var revision int64
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(revision),0)+1 FROM plans WHERE session_id=?", scope.SessionID).Scan(&revision); err != nil {
		return rpc.PlanRevision{}, err
	}
	scope.revision = &revision
	questionsOnly := len(definition.Questions) > 0 && len(definition.Tasks) == 0
	result := rpc.PlanRevision{StartResult: rpc.StartResult{SessionID: scope.SessionID, ProjectID: scope.ProjectID}, Revision: revision, Approval: "pending"}
	var previous planView
	var prior plan.Definition
	if revision > 1 {
		var err error
		previous, err = loadPlan(ctx, tx, rpc.PlanSelector{SessionID: scope.SessionID})
		if err != nil {
			return result, err
		}
		result.ActiveRevision = previous.ActiveRevision
		if previous.Approval == "approved" {
			result.ActiveRevision = previous.Revision
		}
		if err := json.Unmarshal([]byte(previous.definition), &prior); err != nil {
			return result, err
		}
		if method == "plan.import" && previous.questions && len(prior.Tasks) == 0 && len(definition.Tasks) > 0 {
			previous, err = priorTaskPlan(ctx, tx, previous)
			if err != nil {
				return result, err
			}
			prior = plan.Definition{}
			if err := json.Unmarshal([]byte(previous.definition), &prior); err != nil {
				return result, err
			}
		}
		active := prior
		if previous.ActiveRevision != 0 && method == "plan.import" {
			base, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: scope.SessionID, Revision: &previous.ActiveRevision})
			if err != nil {
				return result, err
			}
			active = plan.Definition{}
			if err := json.Unmarshal([]byte(base.definition), &active); err != nil {
				return result, err
			}
		}
		// The export marker is descriptive. Restore it from stored task
		// history before rendering, never from supplied Markdown.
		closed := map[int64]bool{}
		for _, task := range active.Tasks {
			if task.ImportedClosed {
				closed[task.ID] = true
			}
		}
		for i := range definition.Tasks {
			definition.Tasks[i].ImportedClosed = closed[definition.Tasks[i].ID]
		}
		if result.ActiveRevision == 0 && !questionsOnly {
			if err := reopenChangedTasks(ctx, tx, scope, active, definition); err != nil {
				return result, err
			}
		}
	}
	if method == "plan.import" {
		if err := assignExampleIDs(ctx, tx, scope.SessionID, prior, definition); err != nil {
			return result, err
		}
	}
	body, err := json.Marshal(definition)
	if err != nil {
		return result, err
	}
	if result.ActiveRevision == 0 && !questionsOnly {
		if err := updateTasks(ctx, tx, scope.SessionID, string(body)); err != nil {
			return result, err
		}
	} else if len(definition.Questions) == 0 {
		if err := checkTasks(ctx, tx, scope.SessionID, string(body)); err != nil {
			return result, err
		}
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO plans VALUES (?,?,?)", scope.SessionID, revision, string(body))
	if err != nil {
		return result, err
	}
	if result.ActiveRevision != 0 {
		if _, err := tx.ExecContext(ctx, "INSERT INTO plan_drafts VALUES (?,?,?)", scope.SessionID, revision, result.ActiveRevision); err != nil {
			return result, err
		}
	}
	if method == "plan.import" {
		err = importDependencies(ctx, tx, result, previous.Revision, &definition)
	} else {
		err = updateDependencies(ctx, tx, method, params, revision, previous.Revision)
		if err == nil {
			err = loadDependencies(ctx, tx, scope.SessionID, revision, &definition)
		}
	}
	if err != nil {
		return result, err
	}
	// Discard keeps the base revision in both views and uses a longer
	// approval label. Reserve that space before accepting a draft.
	largest := result
	if largest.ActiveRevision != 0 {
		largest.Approval = "discarded"
	}
	return result, definition.CheckSize(largest, "")
}

var editEvents = map[string]string{"plan.edit": "plan-edited", "check.add": "check-added", "check.edit": "check-edited", "check.delete": "check-deleted", "example.add": "example-added", "example.edit": "example-edited", "example.delete": "example-deleted", "criterion.map": "criterion-mapped", "criterion.add": "criterion-added", "criterion.edit": "criterion-edited", "criterion.delete": "criterion-deleted", "requirement.add": "requirement-added", "requirement.edit": "requirement-edited", "requirement.delete": "requirement-deleted", "dependency.remove": "dependency-removed", "dependency.add": "dependency-added", "task.delete": "task-deleted", "task.add": "task-added", "task.edit": "task-edited", "task.move": "task-moved"}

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
			for j, section := range parsed.Tasks[i].Sections {
				if j < len(def.Tasks[i].Sections) && section.Title == "Examples" {
					for k := range section.Examples {
						if k < len(def.Tasks[i].Sections[j].Examples) {
							section.Examples[k].ID = def.Tasks[i].Sections[j].Examples[k].ID
						}
					}
				}
			}
		}
	}
	if !reflect.DeepEqual(parsed, def) {
		return rpc.ErrInvalidPlan
	}
	return nil
}

func reopenChangedTasks(ctx context.Context, tx *sql.Tx, scope *transitionScope, previous, next plan.Definition) error {
	sameShared := plan.SameRules(previous.Shared, next.Shared)
	prior := make(map[int64]plan.Task, len(previous.Tasks))
	for _, task := range previous.Tasks {
		prior[task.ID] = task
	}
	for _, task := range next.Tasks {
		old, ok := prior[task.ID]
		if !ok {
			continue
		}
		if sameShared && plan.SameObligations(old, task) {
			continue
		}
		result, err := tx.ExecContext(ctx, "UPDATE tasks SET state='open' WHERE session_id=? AND task_id=? AND state='closed'", scope.SessionID, task.ID)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count > 0 {
			scope.reopened = append(scope.reopened, task.ID)
		}
	}
	return nil
}
