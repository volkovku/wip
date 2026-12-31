package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	jsonv2 "encoding/json/v2"
)

type SessionMethods struct {
	SetCheckpoint    CheckpointWriter
	PatchCheckpoint  CheckpointPatcher
	RecordCheckBatch CheckBatchWriter
	ShowCheckpoint   CheckpointReader
	AddCorrections   ReviewActivityWriter
	CheckCorrection  ReviewActivityWriter
	EditPlan         PlanEditor
	ListPlan         PlanLister
	FinishSession    SessionWriter
	RecordReview     ReviewWriter
	RecordTaskReview ReviewActivityWriter
	PauseSession     SessionWriter
	ResumeSession    SessionWriter
	Projects         func(context.Context) ([]ProjectSummary, error)
	Sessions         func(context.Context, string) ([]SessionSummary, error)
	// Committed reports the session ID after a successful workflow write.
	Committed       func(string)
	History         HistoryReader
	TaskShow        func(context.Context, string, int64) (TaskDetail, error)
	TaskList        func(context.Context, string) (TaskList, error)
	Next            func(context.Context, string) (SessionNext, error)
	ContextView     func(context.Context, string, *int64, string) (SessionContext, error)
	Context         func(context.Context, string, *int64) (SessionContext, error)
	TrackQuery      QueryTracker
	ReportRejection RejectionWriter
	AddComment      NoteWriter
	AddDecision     NoteWriter
	StartTask       TaskStarter
	BlockTask       TaskWriter
	ReopenTask      TaskWriter
	CompleteTask    TaskWriter
	HandoffTask     TaskWriter
	RecordCheck     CheckWriter
	AddUsage        UsageWriter
	UsageSummary    UsageReader
	ListUsage       UsageLister
	UnblockTask     TaskWriter
	RejectPlan      PlanDecider
	ApprovePlan     PlanDecider
	WaitPlan        PlanWaiter
	DraftPlan       PlanDrafter
	DiscardPlan     PlanDecider
	ReadPlan        PlanReader
	PlanScope       PlanScopeReader
	ImportPlan      PlanImporter
	ValidatePlan    PlanValidator
	FinishStep      StepFinisher
	StartStep       StepStarter
	Now             func() time.Time
	Start           SessionStarter
	Export          SessionExporter
	Status          func(context.Context, string) (SessionStatus, error)
	Stats           StatsReader
}

var ErrSessionNotFound = errors.New("session not found")

type Workflow struct {
	Truncated         []string       `json:"truncated,omitempty"`
	TestingTask       *TaskSummary   `json:"testing_task,omitempty"`
	DeliveryTask      *TaskSummary   `json:"delivery_task,omitempty"`
	ReviewTaskID      int64          `json:"review_task_id,omitempty"`
	Draft             *PlanDraft     `json:"draft,omitempty"`
	CheckpointEventID int64          `json:"checkpoint_event_id,omitempty"`
	Revision          *int64         `json:"revision"`
	Approval          *string        `json:"approval"`
	Stage             string         `json:"stage"`
	Completed         int            `json:"completed"`
	Total             int            `json:"total"`
	Blocked           int            `json:"blocked"`
	Reason            string         `json:"reason"`
	LatestReports     []CheckSummary `json:"latest_reports"`
	OmittedReports    int            `json:"omitted_reports,omitempty"`
	ReportsHint       string         `json:"reports_hint,omitempty"`
}

type SessionStatus struct {
	Work           *WorkTime `json:"work,omitempty"`
	LastActivityAt string    `json:"last_activity_at"`
	SessionID      string    `json:"session_id"`
	ProjectID      string    `json:"project_id"`
	Goal           string    `json:"goal"`
	State          string    `json:"state"`
	Branch         string    `json:"branch"`
	WorkingTree    string    `json:"working_tree"`
	StartedAt      string    `json:"started_at"`
	FinishedAt     *string   `json:"finished_at"`
	Issue          Issue     `json:"issue"`
	Workflow       Workflow  `json:"workflow"`
}

func GetSessionStatus(ctx context.Context, endpoint, credential, selector string) (SessionStatus, error) {
	id, err := uuid.Parse(selector)
	if err != nil {
		return SessionStatus{}, err
	}
	raw, err := call(ctx, endpoint, credential, "session.status", struct {
		SessionID string `json:"session_id"`
	}{selector})
	if err != nil {
		return SessionStatus{}, err
	}
	fields := object(raw)
	var status SessionStatus
	if fields["work"] != nil {
		delete(fields, "work")
	}
	if len(fields) != 11 || !statusWorkflowValid(fields["workflow"]) || fields["finished_at"] == nil || jsonv2.Unmarshal(raw, &status, jsonv2.RejectUnknownMembers(true)) != nil ||
		!status.Work.valid() || status.SessionID != id.String() || !validProjectID(status.ProjectID) ||
		strings.TrimSpace(status.Branch) == "" || strings.TrimSpace(status.WorkingTree) == "" ||
		status.Issue.validate() != nil || status.Goal != Goal(status.Issue.Value) || !validTimes(status) {
		return SessionStatus{}, ErrProtocol
	}
	return status, nil
}

func validIssueKind(kind string) bool {
	return kind == "prompt" || kind == "file" || kind == "url"
}

func parseStamp(stamp string) (time.Time, bool) {
	at, err := time.Parse(time.RFC3339Nano, stamp)
	return at, err == nil && at.Nanosecond()%1000 == 0 && at.UTC().Format(time.RFC3339Nano) == stamp
}

func validTimes(status SessionStatus) bool {
	started, ok := parseStamp(status.StartedAt)
	if !ok {
		return false
	}
	activity, ok := parseStamp(status.LastActivityAt)
	if !ok || activity.Before(started) {
		return false
	}
	if status.FinishedAt == nil {
		return status.State == "open" && status.Workflow.Stage != "finished" && status.Workflow.Stage != "session-resume" || status.State == "paused" && status.Workflow.Stage == "session-resume"
	}
	finished, ok := parseStamp(*status.FinishedAt)
	return ok && status.State == "finished" && status.Workflow.Stage == "finished" && !finished.Before(started) && !activity.Before(finished)
}

func sessionStatus(ctx context.Context, fields map[string]json.RawMessage, methods SessionMethods) (json.RawMessage, *Error) {
	id := querySessionID(fields)
	if len(fields) != 1 || id == "" {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if methods.Status == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	result, err := methods.Status(ctx, id)
	return timedResult(ctx, result, err)
}

func Goal(issue string) string {
	for line := range strings.SplitSeq(issue, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) > 120 {
			return string([]rune(line)[:120]) + "…"
		}
		return line
	}
	return ""
}

// Check the escaped result with the longest microsecond timestamp and a UUID request ID before committing.
func statusFits(params StartParams) bool {
	id := uuid.UUID{}.String()
	status := SessionStatus{
		SessionID: id, ProjectID: params.ProjectID, Goal: Goal(params.Issue.Value), State: "open",
		Branch: params.Branch, WorkingTree: params.WorkingTree, Issue: params.Issue,
		LastActivityAt: "2000-01-01T00:00:00.123456Z", StartedAt: "2000-01-01T00:00:00.123456Z",
	}
	result, err := json.Marshal(status)
	if err != nil {
		return false
	}
	return statusSizeFits(resultSize(json.RawMessage(`"`+id+`"`), result), result)
}

// Allow only the actual encoded members, including their keys and commas.
const workflowAllowance = 8 << 10
const workAllowance = len(`,"work":{"elapsed_us":9223372036854775807,"running_since":"2026-01-01T00:00:00.123456Z"}`)

func statusSizeFits(size int, result json.RawMessage) bool {
	fields := object(result)
	workflow := fields["workflow"]
	if work := fields["work"]; work != nil {
		workSize := len(`,"work":`) + len(work)
		if workSize > workAllowance {
			return false
		}
		size -= workSize
	}
	memberSize := len(`,"workflow":`) + len(workflow)
	return workflow != nil && memberSize <= workflowAllowance && size-memberSize <= maxStatusBytes
}

// Fit whole summaries in event order, accounting for JSON escaping and the
// optional omission count. The recommendation already includes every report.
func (w *Workflow) FitReports(reports []CheckSummary) error {
	w.LatestReports = []CheckSummary{}
	w.OmittedReports = 0
	w.ReportsHint = ""
	base, err := json.Marshal(w)
	if err != nil {
		return err
	}
	size := len(`,"workflow":`) + len(base)
	reserve := 0
	if len(reports) > 0 {
		reserve = omissionBytes(len(reports))
	}
	if w.TestingTask != nil && size+reserve > workflowAllowance {
		// A paused reason can consume most of the allowance after escaping.
		// Preserve the action and identity. Shorten only this status copy.
		task := *w.TestingTask
		round := *task.Testing
		task.Testing = &round
		w.TestingTask = &task
		w.Truncated = slices.Clone(w.Truncated)
		for _, field := range []struct {
			name  string
			value *string
		}{{"testing_task.testing.source_revision", &round.Source.Revision}, {"testing_task.testing.source_digest", &round.Source.Digest}} {
			const limit = 64
			if len(*field.value) <= limit {
				continue
			}
			n := limit
			for !utf8.RuneStart((*field.value)[n]) {
				n--
			}
			*field.value = (*field.value)[:n] + "…"
			if !slices.Contains(w.Truncated, field.name) {
				w.Truncated = append(w.Truncated, field.name)
			}
		}
		base, err = json.Marshal(w)
		if err != nil {
			return err
		}
		size = len(`,"workflow":`) + len(base)
	}
	if w.Draft != nil && size+reserve > workflowAllowance {
		// Keep the actionable workflow reason and trim only the copy of the
		// draft feedback in status. Escaped text can occupy six bytes per byte.
		draft := *w.Draft
		feedback, _ := json.Marshal(draft.Reason)
		limit := workflowAllowance - reserve - size + len(feedback)
		runes := []rune(draft.Reason)
		n := sort.Search(len(runes), func(i int) bool {
			raw, _ := json.Marshal(string(runes[:i+1]) + "…")
			return len(raw) > limit
		})
		draft.Reason = string(runes[:n]) + "…"
		w.Draft = &draft
		trimmed, _ := json.Marshal(draft.Reason)
		size += len(trimmed) - len(feedback)
	}
	for i, report := range reports {
		raw, err := json.Marshal(report)
		if err != nil {
			return err
		}
		size += len(raw)
		if i > 0 {
			size++
		}
		remaining := len(reports) - i - 1
		total := size
		if remaining > 0 {
			total += omissionBytes(remaining)
		}
		if total > workflowAllowance {
			break
		}
		w.LatestReports = append(w.LatestReports, report)
	}
	w.OmittedReports = len(reports) - len(w.LatestReports)
	if w.OmittedReports > 0 {
		w.ReportsHint = "session-history"
	}
	return nil
}

func omissionBytes(count int) int {
	return len(`,"reports_hint":"session-history"`) + len(`,"omitted_reports":`) + len(strconv.Itoa(count))
}

func statusWorkflowValid(raw json.RawMessage) bool {
	var w Workflow
	fields := object(raw)
	if jsonv2.Unmarshal(raw, &w, jsonv2.RejectUnknownMembers(true)) != nil || !validDraft(fields, w.Draft, w.Revision, w.Approval) {
		return false
	}
	if !validTestingTask(fields, w.TestingTask, w.Stage, w.Completed, w.Total) || !validReviewTaskID(fields, w.ReviewTaskID, w.Stage, w.Completed, w.Total) ||
		!validDeliveryTask(fields, w.DeliveryTask, w.Stage, w.Completed, w.Total) {
		return false
	}
	if fields["checkpoint_event_id"] != nil {
		var event int64
		if json.Unmarshal(fields["checkpoint_event_id"], &event) != nil || event <= 0 {
			return false
		}
		delete(fields, "checkpoint_event_id")
	}
	if fields["truncated"] != nil {
		if w.TestingTask == nil || len(w.Truncated) == 0 || len(w.Truncated) > 2 {
			return false
		}
		for _, field := range w.Truncated {
			if field != "testing_task.testing.source_revision" && field != "testing_task.testing.source_digest" {
				return false
			}
		}
		delete(fields, "truncated")
	}
	if len(fields) != 8 && (len(fields) != 10 || fields["omitted_reports"] == nil || fields["reports_hint"] == nil) || !requiredValues(fields, "completed", "total", "blocked") || fields["revision"] == nil || fields["approval"] == nil {
		return false
	}
	if w.LatestReports == nil || !validSummaries(fields["latest_reports"], w.LatestReports, nil) || fields["omitted_reports"] != nil && (w.OmittedReports <= 0 || w.ReportsHint != "session-history") || w.Revision == nil && (len(w.LatestReports) > 0 || w.OmittedReports != 0) || w.Reason == "" || w.Completed < 0 || w.Blocked < 0 || w.Completed > w.Total || w.Blocked > w.Total-w.Completed {
		return false
	}
	return validDecision(w.Revision, w.Approval, w.Draft, w.Stage, w.Total, w.Completed, w.ReviewTaskID, w.DeliveryTask, w.TestingTask) && (w.Stage != "draft-decision" || w.Draft != nil)
}
