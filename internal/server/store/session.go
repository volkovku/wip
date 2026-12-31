package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

type Session struct {
	Usage            *rpc.UsageSummary
	WorkTime         plan.WorkTime
	Page             PageInfo
	Tab              string
	Progress         map[int64]*plan.TaskProgress
	Corrections      []rpc.CorrectionState
	ReviewSuperseded bool
	Checkpoint       *rpc.CheckpointResult
	Review           *rpc.ReviewReport
	Reports          []rpc.CheckSummary
	Commands         *InvocationLog
	Revisions        []int64
	TaskIDs          []int64
	Filter           *int64
	SelectedTask     int64
	Events           []Event
	Status           rpc.SessionStatus
	Next             rpc.SessionNext
	Shared           []plan.Section
	Tasks            []SessionTask
	Steps            []Step
}

type SessionTask struct {
	Testing      *rpc.TestingRound
	Delivery     *rpc.Delivery
	ReviewMarker *rpc.TaskSummary
	TaskReview   *rpc.TaskReviewState
	Corrections  []rpc.CorrectionState
	Reports      []rpc.CheckSummary
	Handoff      *rpc.Handoff
	plan.Task
	State, Holder string
	BlockReason   *string
	Unmet         []int64
	Steps         []Step
}

type Event = rpc.Event

type Step struct {
	ID                               int64
	TaskID                           int64
	Name, Started, Finished, Outcome string
	Observed                         bool
}

// ReadOverview returns the session summary and task details without activity lists.
func ReadOverview(ctx context.Context, db *sql.DB, id string) (Session, error) {
	return readSession(ctx, db, id, nil, "", nil)
}

// ReadSession returns one coherent snapshot without tracking an invocation.
func ReadSession(ctx context.Context, db *sql.DB, id string, task *int64, commands bool) (Session, error) {
	tab := ""
	if commands {
		tab = "commands"
	}
	return ReadSessionPage(ctx, db, id, task, tab, HistoryPage{})
}

// ReadSessionPage shares the same task selector across all activity tabs.
func ReadSessionPage(ctx context.Context, db *sql.DB, id string, task *int64, tab string, page HistoryPage) (Session, error) {
	return readSession(ctx, db, id, task, tab, &page)
}

func readSession(ctx context.Context, db *sql.DB, id string, task *int64, tab string, page *HistoryPage) (Session, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback()
	status, w, next, err := readStatus(ctx, tx, id)
	if err != nil {
		return Session{}, err
	}
	result := Session{Tab: tab, Corrections: w.finalFindings.items, ReviewSuperseded: w.review != nil && !w.reviewCurrent, Status: status, Next: next, Filter: task, Reports: w.reports, Review: w.review}
	if page == nil {
		result.Usage, err = ReadUsageSummary(ctx, tx, id)
		if err != nil {
			return Session{}, err
		}
	}
	if status.Workflow.CheckpointEventID > 0 {
		checkpoint, err := latestCheckpoint(ctx, tx, id)
		if err != nil {
			return Session{}, err
		}
		result.Checkpoint = &checkpoint
	}
	if task != nil {
		result.SelectedTask = *task
	}
	taskIndex := make(map[int64]int)
	if w.identity.Revision != nil {
		clocks := w.clocks
		if clocks == nil {
			clocks, err = readTaskClocks(ctx, tx, id)
			if err != nil {
				return Session{}, err
			}
		}
		now := time.Now()
		result.Progress = clocks.progress(w, now)
		if page == nil {
			result.WorkTime = clocks.workTime(now, status.State == "finished")
		}
		var def plan.Definition
		if err := json.Unmarshal([]byte(w.view.definition), &def); err != nil {
			return Session{}, err
		}
		result.Shared = def.Shared
		planIndex := 0
		for i, task := range w.tasks {
			taskIndex[task.TaskID] = i
			if task.Delivery != nil {
				result.Tasks = append(result.Tasks, SessionTask{Task: plan.Task{ID: task.TaskID, Summary: task.Summary}, State: task.Status, Delivery: task.Delivery, Unmet: task.unmet})
				continue
			}
			if task.Testing != nil {
				result.Tasks = append(result.Tasks, SessionTask{Task: plan.Task{ID: task.TaskID, Summary: task.Summary}, State: task.Status, Testing: task.Testing, Unmet: task.unmet})
				continue
			}
			if task.ReviewTask {
				result.Tasks = append(result.Tasks, SessionTask{Task: plan.Task{ID: task.TaskID, Summary: task.Summary, Details: task.reviewDetails}, State: task.Status, ReviewMarker: &task.TaskSummary})
				continue
			}
			result.Tasks = append(result.Tasks, SessionTask{
				Task: def.Tasks[planIndex], State: task.Status, Holder: task.holder,
				BlockReason: task.blockReason, Unmet: task.unmet, TaskReview: task.review, Corrections: task.corrections.items,
			})
			planIndex++
		}
		if err := result.readTaskChecks(ctx, tx, taskIndex); err != nil {
			return Session{}, err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT step_id, coalesce(task_id,0), name, started_at, finished_at, coalesce(outcome,'open'), finish_observed
 FROM steps WHERE session_id=? ORDER BY step_id`, id)
	if err != nil {
		return Session{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var step Step
		var started int64
		var finished sql.NullInt64
		if err := rows.Scan(&step.ID, &step.TaskID, &step.Name, &started, &finished, &step.Outcome, &step.Observed); err != nil {
			return Session{}, err
		}
		step.Started = time.UnixMicro(started).UTC().Format(time.RFC3339Nano)
		if finished.Valid {
			step.Finished = time.UnixMicro(finished.Int64).UTC().Format(time.RFC3339Nano)
		}
		if tab == "steps" && (task == nil || step.TaskID == *task) {
			result.Steps = append(result.Steps, step)
		}
		if i, ok := taskIndex[step.TaskID]; ok {
			result.Tasks[i].Steps = append(result.Tasks[i].Steps, step)
		}
	}
	if err := rows.Err(); err != nil {
		return Session{}, err
	}
	if err := result.readDetails(ctx, tx, taskIndex); err != nil {
		return Session{}, err
	}
	if page == nil {
		return result, nil
	}
	if tab == "commands" {
		log, err := readInvocations(ctx, tx, id, task, nil)
		if err != nil {
			return Session{}, err
		}
		log.Rows = pageRows(log.Rows, func(c Invocation) int64 { return c.ID }, *page, &result.Page)
		result.Commands = &log
	} else if tab == "steps" {
		result.Steps = pageRows(result.Steps, func(s Step) int64 { return s.ID }, *page, &result.Page)
	} else if err := result.readEventPage(ctx, tx, *page); err != nil {
		return Session{}, err
	}
	if err := result.readTaskIDs(ctx, tx); err != nil {
		return Session{}, err
	}
	return result, nil
}
