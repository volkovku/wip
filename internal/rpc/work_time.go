package rpc

import (
	"context"
	"encoding/json"
)

const workTimeHeader = "Wip-Work-Time"

type workTimeKey struct{}

// Earlier clients strictly validate both fields and task states. They see
// active review markers as open pending decisions, with no synthetic claim.
func (task *TaskSummary) omitTiming() {
	task.Work = nil
	task.ReviewAttempt = nil
	if task.ReviewTask && task.Status == "active" {
		task.Status = "open"
	}
}

func (next *SessionNext) omitTiming() {
	next.ReviewAttempt = nil
	if next.TestingTask != nil {
		next.TestingTask.omitTiming()
	}
	if next.DeliveryTask != nil {
		next.DeliveryTask.omitTiming()
	}
}

// Project the response before encoding and recording invocation size. This
// is a single query even for clients that do not advertise the capability.
func timedResult(ctx context.Context, result any, err error) (json.RawMessage, *Error) {
	if err != nil || ctx.Value(workTimeKey{}) == true {
		return queryResult(result, err)
	}
	switch value := result.(type) {
	case TaskList:
		for i := range value.Tasks {
			value.Tasks[i].omitTiming()
		}
		result = value
	case TaskDetail:
		value.omitTiming()
		result = value
	case SessionNext:
		value.omitTiming()
		result = value
	case SessionStatus:
		value.Work = nil
		if value.Workflow.TestingTask != nil {
			value.Workflow.TestingTask.omitTiming()
		}
		if value.Workflow.DeliveryTask != nil {
			value.Workflow.DeliveryTask.omitTiming()
		}
		result = value
	case SessionContext:
		value.Work = nil
		if value.TestingTask != nil {
			value.TestingTask.omitTiming()
		}
		if value.Task != nil {
			value.Task.omitTiming()
		}
		if value.DeliveryTask != nil {
			value.DeliveryTask.omitTiming()
		}
		result = value
	case SessionExport:
		value.Work = nil
		value.Next.omitTiming()
		for i := range value.Tasks {
			value.Tasks[i].omitTiming()
		}
		result = value
	}
	return queryResult(result, nil)
}
