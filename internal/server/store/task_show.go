package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func TaskShow(db *sql.DB) func(context.Context, string, int64) (rpc.TaskDetail, error) {
	return func(ctx context.Context, id string, task int64) (rpc.TaskDetail, error) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return rpc.TaskDetail{}, err
		}
		defer tx.Rollback()
		result, err := taskDetail(ctx, tx, id, task)
		if err != nil {
			return result, err
		}
		clocks, err := readTaskClocks(ctx, tx, id)
		if err != nil {
			return result, err
		}
		result.Work = clocks.clock(task).work(result.Status, clocks.global)
		return result, nil
	}
}
func checkTaskSize(ctx context.Context, tx *sql.Tx, id string, task int64, revision *int64) error {
	var w workflow
	var err error
	if revision == nil {
		w, err = readWorkflow(ctx, tx, id, task)
	} else {
		view, loadErr := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: id, Revision: revision})
		w, err = readWorkflowView(ctx, tx, id, task, view, nil, loadErr)
	}
	if err != nil {
		return err
	}
	detail, err := detailFromWorkflow(ctx, tx, id, task, w)
	if err != nil {
		return err
	}
	return verifyTaskSize(detail)
}

// Approval and shared edits can affect the entire plan. Read membership,
// progress and the definition once, then check each projected response.
func checkPlanTaskSizes(ctx context.Context, tx *sql.Tx, id string, revision *int64) error {
	view, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: id, Revision: revision})
	if err != nil {
		return err
	}
	w, err := readWorkflowView(ctx, tx, id, 0, view, nil, nil)
	if err != nil {
		return err
	}
	var def plan.Definition
	if err := json.Unmarshal([]byte(view.definition), &def); err != nil {
		return err
	}
	reports := map[int64][]rpc.CheckSummary{}
	if err := readChecks(ctx, tx, id, view.Revision, nil, true, 0, func(_ int64, task int64, summary rpc.CheckSummary, _ rpc.Source) {
		reports[task] = append(reports[task], summary)
	}); err != nil {
		return err
	}
	for i, task := range def.Tasks {
		detail, err := buildTaskDetail(ctx, tx, w, w.tasks[i], def.Shared, task)
		if err != nil {
			return err
		}
		detail.LatestReports = reports[task.ID]
		if err := verifyTaskSize(detail); err != nil {
			return err
		}
	}
	return nil
}

func verifyTaskSize(detail rpc.TaskDetail) error {
	// A later decision can lengthen the approval and an unrelated event can
	// increase the number of digits in the next task version.
	longestApproval := "approved"
	detail.Approval = &longestApproval
	detail.Version = math.MaxInt64
	// A later step or hold can add a live anchor and grow the recorded total
	// without changing the handoff or the plan. Reserve the longest wire form.
	detail.Work = &rpc.WorkTime{ElapsedUS: math.MaxInt64, RunningSince: "2026-01-01T00:00:00.123456Z"}
	raw, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	if !rpc.ResultFits(json.RawMessage(`"00000000-0000-0000-0000-000000000000"`), raw) {
		return rpc.ErrTaskTooLarge
	}
	return nil
}
func taskDetail(ctx context.Context, tx *sql.Tx, id string, task int64) (rpc.TaskDetail, error) {
	w, err := readWorkflow(ctx, tx, id, task)
	if err != nil {
		return rpc.TaskDetail{}, err
	}
	if len(w.tasks) == 0 && w.identity.Revision != nil {
		full, err := readWorkflow(ctx, tx, id, 0)
		if err != nil {
			return rpc.TaskDetail{}, err
		}
		for _, marker := range full.delivery {
			if marker.TaskID == task {
				return buildTaskDetail(ctx, tx, full, marker, nil, plan.Task{})
			}
		}
		tasks, err := reviewTasks(ctx, tx, w.view)
		if err != nil {
			return rpc.TaskDetail{}, err
		}
		for _, marker := range tasks {
			if marker.TaskID == task {
				if marker.Finding != 0 {
					if err := marker.loadFinding(ctx, tx, w.view); err != nil {
						return rpc.TaskDetail{}, err
					}
				}
				return buildTaskDetail(ctx, tx, w, marker, nil, plan.Task{Details: marker.reviewDetails})
			}
		}
	}
	return detailFromWorkflow(ctx, tx, id, task, w)
}
func detailFromWorkflow(ctx context.Context, tx *sql.Tx, id string, task int64, w workflow) (rpc.TaskDetail, error) {
	if w.identity.Revision == nil {
		return rpc.TaskDetail{}, rpc.ErrPlanNotFound
	}
	if len(w.tasks) == 0 {
		return rpc.TaskDetail{}, rpc.ErrTaskNotFound
	}
	state := w.tasks[0]
	sections, err := w.sharedSections(ctx, tx)
	if err != nil {
		return rpc.TaskDetail{}, err
	}
	selected, err := w.view.taskDefinition(ctx, tx, task)
	if err != nil {
		return rpc.TaskDetail{}, err
	}
	result, err := buildTaskDetail(ctx, tx, w, state, sections, selected)
	if err != nil {
		return result, err
	}
	result.LatestReports, err = latestChecks(ctx, tx, id, w.view.Revision, &task)
	return result, err
}

func (w workflow) sharedSections(ctx context.Context, tx *sql.Tx) ([]plan.Section, error) {
	var shared string
	err := tx.QueryRowContext(ctx, `SELECT coalesce(json_extract(?, '$.Shared'),'[]')`, w.view.definition).Scan(&shared)
	if err != nil {
		return nil, err
	}
	var sections []plan.Section
	err = json.Unmarshal([]byte(shared), &sections)
	return sections, err
}

func buildTaskDetail(ctx context.Context, tx *sql.Tx, w workflow, state taskState, sections []plan.Section, selected plan.Task) (rpc.TaskDetail, error) {
	id, task := w.view.SessionID, state.TaskID
	result := rpc.TaskDetail{QueryIdentity: w.identity, TaskSummary: state.TaskSummary, Version: state.version, SharedRequirements: []rpc.Rule{}, Requirements: []rpc.Rule{}, Criteria: []rpc.Rule{}, UnmetPrerequisites: []int64{}}
	result.TaskReview = state.review
	result.Corrections = state.corrections.items
	if result.Corrections == nil && !state.ReviewTask && state.Delivery == nil {
		result.Corrections = w.finalFindings.items
	}
	result.BlockReason = state.blockReason
	result.UnmetPrerequisites = state.unmet
	if state.stepID.Valid {
		result.Claim = &rpc.Claim{Actor: state.holder, StepID: state.stepID.Int64}
	}
	result.Details = selected.Details
	if err := resultSections(&result, sections, true); err != nil {
		return rpc.TaskDetail{}, err
	}
	if err := resultSections(&result, selected.Sections, false); err != nil {
		return rpc.TaskDetail{}, err
	}
	if state.handoff {
		var report string
		err := tx.QueryRowContext(ctx, `SELECT json_object('reporter',reporter,'done',json(done),'remaining',json(remaining),'decisions',json(decisions),'uncertainties',json(uncertainties))
FROM task_handoffs WHERE session_id=? AND task_id=? ORDER BY handoff_id DESC LIMIT 1`, id, task).Scan(&report)
		if err != nil {
			return rpc.TaskDetail{}, err
		}
		if err := json.Unmarshal([]byte(report), &result.Handoff); err != nil {
			return rpc.TaskDetail{}, err
		}
	}
	return result, nil
}

func resultSections(result *rpc.TaskDetail, sections []plan.Section, shared bool) error {
	for _, section := range sections {
		switch section.Title {
		case "Checks":
			if shared {
				result.SessionChecks = &section.Body
			} else {
				result.Checks = &section.Body
			}
		case "Examples":
			text := section.Text()
			result.Examples = &text
		default:
			kind, number, _ := strings.Cut(section.Title, " ")
			id, err := strconv.ParseInt(number, 10, 64)
			if err != nil {
				return err
			}
			rule := rpc.Rule{ID: id, Text: section.Body}
			switch {
			case shared:
				result.SharedRequirements = append(result.SharedRequirements, rule)
			case kind == "Criterion":
				result.Criteria = append(result.Criteria, rule)
			default:
				result.Requirements = append(result.Requirements, rule)
			}
		}
	}
	return nil
}

func (view planView) taskDefinition(ctx context.Context, tx *sql.Tx, task int64) (plan.Task, error) {
	var raw string
	var selected plan.Task
	err := tx.QueryRowContext(ctx, `SELECT item.value FROM json_each(?,'$.Tasks') item WHERE json_extract(item.value,'$.ID')=?`, view.definition, task).Scan(&raw)
	if err != nil {
		return selected, err
	}
	err = json.Unmarshal([]byte(raw), &selected)
	return selected, err
}
