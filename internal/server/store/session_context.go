package store

import (
	"context"
	"database/sql"

	"github.com/volkovku/wip/internal/rpc"
)

const contextListLimit = 3

func SessionContext(db *sql.DB) func(context.Context, string, *int64) (rpc.SessionContext, error) {
	read := SessionContextView(db)
	return func(ctx context.Context, id string, task *int64) (rpc.SessionContext, error) {
		return read(ctx, id, task, "")
	}
}

func SessionContextView(db *sql.DB) func(context.Context, string, *int64, string) (rpc.SessionContext, error) {
	return func(ctx context.Context, id string, task *int64, view string) (rpc.SessionContext, error) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return rpc.SessionContext{}, err
		}
		defer tx.Rollback()
		status, w, next, err := readStatus(ctx, tx, id)
		if err != nil {
			return rpc.SessionContext{}, err
		}
		result := rpc.SessionContext{
			Work: status.Work, QueryIdentity: next.QueryIdentity, State: status.State, Completed: next.Completed, Total: next.Total, Blocked: w.blocked,
			Action: next.Action, TaskID: next.TaskID, ReviewTaskID: next.ReviewTaskID, DeliveryTask: next.DeliveryTask, Draft: next.Draft,
			Claims: []rpc.ContextClaim{}, Blockers: []rpc.ContextBlock{}, Source: w.source,
		}
		result.Branch = limit(&result, "branch", status.Branch, 512)
		result.WorkingTree = limit(&result, "working_tree", status.WorkingTree, 1024)
		result.ProjectID = limit(&result, "project_id", status.ProjectID, 512)
		result.Goal = limit(&result, "goal", next.Goal, 512)
		result.Actor = limit(&result, "actor", next.Actor, 256)
		result.Reason = limit(&result, "reason", next.Reason, 1024)
		result.TestingTask = compactTestingTask(next.TestingTask, "testing_task.testing", &result.Truncated)
		if result.Draft != nil {
			result.Draft.Reason = limit(&result, "draft.reason", result.Draft.Reason, 256)
		}
		if result.DeliveryTask != nil {
			summary := *result.DeliveryTask
			delivery := *summary.Delivery
			summary.Delivery = &delivery
			result.DeliveryTask = &summary
			result.DeliveryTask.Delivery.Destination = limit(&result, "delivery_task.destination", result.DeliveryTask.Delivery.Destination, 512)
			result.DeliveryTask.Delivery.Actor = limit(&result, "delivery_task.actor", result.DeliveryTask.Delivery.Actor, 256)
		}
		if result.Source != nil {
			source := *result.Source
			result.Source = &source
			result.Source.Revision = limit(&result, "source.source_revision", result.Source.Revision, 256)
			result.Source.Digest = limit(&result, "source.source_digest", result.Source.Digest, 256)
		}
		if status.Workflow.CheckpointEventID != 0 {
			checkpoint, err := latestCheckpoint(ctx, tx, id)
			if err != nil {
				return result, err
			}
			result.Checkpoint = compactCheckpoint(&result, checkpoint)
		}
		if view != "" {
			result.View = &rpc.ContextView{}
		}
		if result.Revision == nil {
			if task != nil {
				return result, rpc.ErrPlanNotFound
			}
			return result, nil
		}
		result.Checks, err = w.sessionChecks(ctx, tx)
		if err != nil {
			return result, err
		}
		if first := result.Checks.First; first != nil {
			first.Name = limit(&result, "checks.first.name", first.Name, 256)
		}
		selected := task
		if selected == nil {
			selected = next.TaskID
			if next.ReviewTaskID != 0 {
				selected = &next.ReviewTaskID
			} else if next.DeliveryTask != nil {
				selected = &next.DeliveryTask.TaskID
			} else if next.TestingTask != nil {
				selected = &next.TestingTask.TaskID
			}
		}
		var selectedState *taskState
		for _, state := range w.tasks {
			if state.stepID.Valid {
				if len(result.Claims) < contextListLimit {
					result.Claims = append(result.Claims, rpc.ContextClaim{TaskID: state.TaskID, Claim: rpc.Claim{Actor: limit(&result, "claims.actor", state.holder, 256), StepID: state.stepID.Int64}})
				} else {
					result.OmittedClaims++
				}
				if selected == nil {
					selected = &state.TaskID
				}
			}
			if state.Status == "blocked" {
				if len(result.Blockers) < contextListLimit {
					reason := "Unmet prerequisites"
					if state.blockReason != nil {
						reason = limit(&result, "blockers.reason", *state.blockReason, 256)
					}
					result.Blockers = append(result.Blockers, rpc.ContextBlock{TaskID: state.TaskID, Reason: reason})
				} else {
					result.OmittedBlockers++
				}
			}
			if selected != nil && *selected == state.TaskID {
				if state.version == 0 {
					if err := w.view.readTaskVersion(ctx, tx, &state); err != nil {
						return result, err
					}
				}
				selectedState = &state
				result.Task = compactTask(&result, state)
			}
		}
		if selected != nil && result.Task == nil {
			return result, rpc.ErrTaskNotFound
		}
		result.View, err = w.contextView(ctx, tx, view, selectedState, next)
		return result, err
	}
}

func compactTask(result *rpc.SessionContext, state taskState) *rpc.ContextTask {
	task := &rpc.ContextTask{TaskSummary: state.TaskSummary, Version: state.version, UnmetPrerequisites: state.unmet}
	task.Summary = limit(result, "task.summary", task.Summary, 256)
	if task.Testing != nil {
		task.Testing = compactTestingTask(&state.TaskSummary, "task.testing", &result.Truncated).Testing
	}
	if task.Delivery != nil && result.DeliveryTask != nil && task.TaskID == result.DeliveryTask.TaskID {
		task.Delivery = result.DeliveryTask.Delivery
	} else if task.Delivery != nil {
		delivery := *task.Delivery
		task.Delivery = &delivery
		task.Delivery.Destination = limit(result, "task.delivery.destination", task.Delivery.Destination, 512)
		task.Delivery.Actor = limit(result, "task.delivery.actor", task.Delivery.Actor, 256)
	}
	if state.stepID.Valid {
		task.Claim = &rpc.Claim{StepID: state.stepID.Int64, Actor: limit(result, "task.claim.actor", state.holder, 256)}
	}
	if state.blockReason != nil {
		reason := limit(result, "task.block_reason", *state.blockReason, 256)
		task.BlockReason = &reason
	}
	if task.UnmetPrerequisites == nil {
		task.UnmetPrerequisites = []int64{}
	}
	if len(task.UnmetPrerequisites) > contextListLimit {
		task.OmittedPrerequisites = len(task.UnmetPrerequisites) - contextListLimit
		task.UnmetPrerequisites = task.UnmetPrerequisites[:contextListLimit]
	}
	return task
}

func compactCheckpoint(result *rpc.SessionContext, checkpoint rpc.CheckpointResult) *rpc.ContextCheckpoint {
	report := checkpoint.Report
	return &rpc.ContextCheckpoint{
		EventID: checkpoint.EventID, Revision: report.Revision, TaskID: report.TaskID,
		BaseCommit:       limit(result, "checkpoint.base_commit", report.BaseCommit, 256),
		InitialSnapshot:  limit(result, "checkpoint.initial_snapshot", report.InitialSnapshot, 512),
		VerifiedSnapshot: limit(result, "checkpoint.verified_snapshot", report.VerifiedSnapshot, 512),
		VerifiedDigest:   limit(result, "checkpoint.verified_digest", report.VerifiedDigest, 256),
		TaskSnapshot:     limit(result, "checkpoint.task_snapshot", report.TaskSnapshot, 512),
		Blocker:          limit(result, "checkpoint.blocker", report.Blocker, 256),
	}
}

func limit(result *rpc.SessionContext, field, value string, max int) string {
	return limitField(&result.Truncated, field, value, max)
}

func limitField(truncated *[]string, field, value string, max int) string {
	if len(value) > max {
		*truncated = append(*truncated, field)
	}
	return excerpt(value, max)
}

// Keep the full source in the workflow, task detail and export. The two
// compact views identify every abbreviated copy for a full task-show lookup.
func compactTestingTask(task *rpc.TaskSummary, field string, truncated *[]string) *rpc.TaskSummary {
	if task == nil {
		return nil
	}
	summary := *task
	round := *task.Testing
	round.Source.Revision = limitField(truncated, field+".source_revision", round.Source.Revision, 256)
	round.Source.Digest = limitField(truncated, field+".source_digest", round.Source.Digest, 256)
	summary.Testing = &round
	return &summary
}
