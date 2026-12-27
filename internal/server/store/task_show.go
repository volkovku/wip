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
		return taskDetail(ctx, tx, id, task)
	}
}
func checkTaskSize(ctx context.Context, tx *sql.Tx, id string, task int64) error {
	detail, err := taskDetail(ctx, tx, id, task)
	if err != nil {
		return err
	}
	// A later decision can lengthen the approval and an unrelated event can
	// increase the number of digits in the next task version.
	longestApproval := "approved"
	detail.Approval = &longestApproval
	detail.Version = math.MaxInt64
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
	if w.identity.Revision == nil {
		return rpc.TaskDetail{}, rpc.ErrPlanNotFound
	}
	if len(w.tasks) == 0 {
		return rpc.TaskDetail{}, rpc.ErrTaskNotFound
	}
	state := w.tasks[0]
	result := rpc.TaskDetail{QueryIdentity: w.identity, TaskSummary: state.TaskSummary, Version: state.version, SharedRequirements: []rpc.Rule{}, Requirements: []rpc.Rule{}, Criteria: []rpc.Rule{}, UnmetPrerequisites: []int64{}}
	result.TaskReview = state.review
	result.Corrections = state.corrections.items
	if result.Corrections == nil {
		result.Corrections = w.finalFindings.items
	}
	result.BlockReason = state.blockReason
	result.UnmetPrerequisites = state.unmet
	if state.stepID.Valid {
		result.Claim = &rpc.Claim{Actor: state.holder, StepID: state.stepID.Int64}
	}
	var shared string
	err = tx.QueryRowContext(ctx, `SELECT coalesce(json_extract(?, '$.Shared'),'[]')`, w.view.definition).Scan(&shared)
	if err != nil {
		return rpc.TaskDetail{}, err
	}
	var sections []plan.Section
	if err := json.Unmarshal([]byte(shared), &sections); err != nil {
		return rpc.TaskDetail{}, err
	}
	selected, err := w.view.taskDefinition(ctx, tx, task)
	if err != nil {
		return rpc.TaskDetail{}, err
	}
	result.Details = selected.Details
	if err := resultSections(&result, sections, true); err != nil {
		return rpc.TaskDetail{}, err
	}
	if err := resultSections(&result, selected.Sections, false); err != nil {
		return rpc.TaskDetail{}, err
	}
	result.LatestReports, err = latestChecks(ctx, tx, id, w.view.Revision, &task)
	if err != nil {
		return rpc.TaskDetail{}, err
	}
	if state.handoff {
		var report string
		err = tx.QueryRowContext(ctx, `SELECT json_object('reporter',reporter,'done',json(done),'remaining',json(remaining),'decisions',json(decisions),'uncertainties',json(uncertainties))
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
			result.Examples = &section.Body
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
