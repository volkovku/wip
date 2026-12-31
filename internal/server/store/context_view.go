package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func (w workflow) contextView(ctx context.Context, tx *sql.Tx, name string, selected *taskState, next rpc.SessionNext) (*rpc.ContextView, error) {
	if name == "" {
		return nil, nil
	}
	view := &rpc.ContextView{}
	if w.identity.Approval == nil || *w.identity.Approval != "approved" {
		return view, nil
	}
	switch name {
	case "delivery":
		if err := w.contextDelivery(ctx, tx, view); err != nil {
			return nil, err
		}
	case "review":
		w.contextReview(next, selected, view)
	case "verify":
		if err := w.contextVerify(ctx, tx, selected, view); err != nil {
			return nil, err
		}
	case "task":
		if selected != nil {
			if err := w.contextContract(ctx, tx, *selected, view); err != nil {
				return nil, err
			}
		}
	}
	return view, nil
}

func (w workflow) contextContract(ctx context.Context, tx *sql.Tx, state taskState, view *rpc.ContextView) error {
	var shared []plan.Section
	var task plan.Task
	if state.ReviewTask || state.Testing != nil {
		task.Details = state.reviewDetails
	} else if state.Delivery != nil {
		if len(w.delivery) > 1 && state.TaskID == w.delivery[1].TaskID {
			task.Requires = []int64{w.delivery[0].TaskID}
		}
	} else {
		var err error
		shared, err = w.sharedSections(ctx, tx)
		if err != nil {
			return err
		}
		task, err = w.view.taskDefinition(ctx, tx, state.TaskID)
		if err != nil {
			return err
		}
		var ids string
		if err = tx.QueryRowContext(ctx, `SELECT json_group_array(prerequisite_id ORDER BY prerequisite_id) FROM task_dependencies WHERE session_id=? AND revision=? AND task_id=?`, w.view.SessionID, w.view.Revision, state.TaskID).Scan(&ids); err != nil {
			return err
		}
		if err = json.Unmarshal([]byte(ids), &task.Requires); err != nil {
			return err
		}
	}
	detail, err := buildTaskDetail(ctx, tx, w, state, shared, task)
	if err != nil {
		return err
	}
	contract := &rpc.ContextContract{
		TaskID: state.TaskID, Revision: w.view.Revision, Details: detail.Details,
		SharedRequirements: detail.SharedRequirements, Requirements: detail.Requirements,
		Requires: append([]int64{}, task.Requires...), UnmetPrerequisites: append([]int64{}, state.unmet...),
		Criteria: detail.Criteria, Examples: detail.Examples, Checks: plan.RequiredChecks(task.Sections),
		SessionChecks: plan.RequiredChecks(shared), Handoff: detail.Handoff,
	}
	view.Contract = contract
	if view.Fits() {
		return nil
	}

	// Reserve space for all omission counts and recovery commands before
	// admitting whole fields. A large value must not suppress smaller ones.
	full := *contract
	*contract = rpc.ContextContract{TaskID: full.TaskID, Revision: full.Revision}
	view.Omitted = map[string]int{}
	view.FollowUp = []string{fmt.Sprintf("wip task-show %d --session-id %s --json", state.TaskID, w.view.SessionID)}
	if len(full.Requires) > 0 && state.Delivery == nil {
		view.FollowUp = append(view.FollowUp, fmt.Sprintf("wip plan-export --revision %d --session-id %s --json", w.view.Revision, w.view.SessionID))
	}
	for key, count := range map[string]int{
		"requires": len(full.Requires), "unmet_prerequisites": len(full.UnmetPrerequisites),
		"shared_requirements": len(full.SharedRequirements), "requirements": len(full.Requirements),
		"criteria": len(full.Criteria), "checks": len(full.Checks), "session_checks": len(full.SessionChecks),
	} {
		if count > 0 {
			view.Omitted[key] = count
		}
	}
	if full.Details != "" {
		view.Omitted["details"] = 1
	}
	if full.Examples != nil {
		view.Omitted["examples"] = 1
	}
	if full.Handoff != nil {
		view.Omitted["handoff"] = 1
	}

	fitPrefix(view, "requires", &contract.Requires, full.Requires)
	fitPrefix(view, "unmet_prerequisites", &contract.UnmetPrerequisites, full.UnmetPrerequisites)
	fitPrefix(view, "checks", &contract.Checks, full.Checks)
	fitPrefix(view, "criteria", &contract.Criteria, full.Criteria)
	fitPrefix(view, "requirements", &contract.Requirements, full.Requirements)
	fitPrefix(view, "shared_requirements", &contract.SharedRequirements, full.SharedRequirements)
	fitPrefix(view, "session_checks", &contract.SessionChecks, full.SessionChecks)
	fitField(view, "details", &contract.Details, full.Details)
	fitField(view, "examples", &contract.Examples, full.Examples)
	fitField(view, "handoff", &contract.Handoff, full.Handoff)
	if view.Omitted["requires"] == 0 {
		view.FollowUp = view.FollowUp[:1]
	}
	return nil
}

func fitField[T any](view *rpc.ContextView, key string, dest *T, value T) {
	if view.Omitted[key] == 0 {
		return
	}
	*dest = value
	delete(view.Omitted, key)
	if !view.Fits() {
		var zero T
		*dest = zero
		view.Omitted[key] = 1
	}
}

func fitPrefix[T any](view *rpc.ContextView, key string, dest *[]T, all []T) {
	fitPrefixWith(view, key, dest, all, view.Fits)
}

func fitPrefixWith[T any](view *rpc.ContextView, key string, dest *[]T, all []T, fits func() bool) {
	priorOmitted := max(0, view.Omitted[key]-len(all))
	set := func(n int) {
		*dest = all[:n]
		if n == len(all) && priorOmitted == 0 {
			delete(view.Omitted, key)
		} else {
			view.Omitted[key] = priorOmitted + len(all) - n
		}
	}
	lo, hi := 0, len(all)
	for lo < hi {
		n := (lo + hi + 1) / 2
		set(n)
		if fits() {
			lo = n
		} else {
			hi = n - 1
		}
	}
	set(lo)
}
