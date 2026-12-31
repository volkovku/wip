package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"slices"
	"uuid"
)

type StatsParams struct {
	SessionID string `json:"session_id"`
	Before    int64  `json:"-"`
	Page      int64  `json:"page,omitempty"`
	Stage     string `json:"stage,omitempty"`
}

type SessionStats struct {
	StartResult
	StartedAt   string        `json:"started_at"`
	FinishedAt  *string       `json:"finished_at"`
	ObservedAt  string        `json:"observed_at"`
	WallUS      int64         `json:"wall_us"`
	Work        *WorkTime     `json:"work,omitempty"`
	ActiveUS    *int64        `json:"active_us"`
	OutsideUS   int64         `json:"outside_us"`
	NonWorkUS   int64         `json:"non_work_us"`
	Coverage    string        `json:"coverage"`
	Stages      []StatsGroup  `json:"stages"`
	OverlapUS   int64         `json:"overlap_us"`
	Waits       []StatsGroup  `json:"waits"`
	Actors      []StatsGroup  `json:"actors"`
	Sources     []StatsGroup  `json:"sources"`
	Counts      StatsCounts   `json:"counts"`
	Details     []StatsDetail `json:"details"`
	Page        StatsPage     `json:"page"`
	Stage       string        `json:"stage,omitempty"`
	ActorTotal  int           `json:"actor_total"`
	SourceTotal int           `json:"source_total"`
	Commands    StatsCommands `json:"commands"`
	Usage       *UsageSummary `json:"usage,omitempty"`
}

type StatsReader func(context.Context, StatsParams) (SessionStats, error)

func GetSessionStats(ctx context.Context, endpoint, credential string, params StatsParams) (SessionStats, error) {
	id, err := uuid.Parse(params.SessionID)
	if err != nil {
		return SessionStats{}, err
	}
	raw, err := call(ctx, endpoint, credential, "session.stats", params)
	if err != nil {
		return SessionStats{}, err
	}
	var result SessionStats
	fields := object(raw)
	if !requiredValues(fields, "wall_us", "outside_us", "non_work_us") || fields["finished_at"] == nil || fields["active_us"] == nil ||
		jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || result.SessionID != id.String() || !validProjectID(result.ProjectID) || !result.valid(fields) || !result.validSummary(fields, params) {
		return SessionStats{}, ErrProtocol
	}
	return result, nil
}

func (s SessionStats) valid(fields map[string]json.RawMessage) bool {
	start, ok := parseStamp(s.StartedAt)
	if !ok {
		return false
	}
	now, ok := parseStamp(s.ObservedAt)
	if !ok || now.Before(start) {
		return false
	}
	end := now
	if s.FinishedAt != nil {
		end, ok = parseStamp(*s.FinishedAt)
		if !ok || end.Before(start) || end.After(now) || s.Work != nil && s.Work.RunningSince != "" {
			return false
		}
	}
	if s.WallUS != end.UnixMicro()-start.UnixMicro() || s.WallUS < 0 || s.NonWorkUS < 0 || s.NonWorkUS > s.WallUS || s.OutsideUS < 0 {
		return false
	}
	if s.Work == nil {
		return fields["work"] == nil && s.Coverage == "missing" && s.ActiveUS == nil && s.OutsideUS == 0 && s.NonWorkUS == s.WallUS
	}
	work := object(fields["work"])
	return requiredValues(work, "elapsed_us") && (work["running_since"] == nil || s.Work.RunningSince != "") && s.Work.valid() &&
		(s.Coverage == "measured" || s.Coverage == "partial") && s.ActiveUS != nil && *s.ActiveUS == s.Work.Elapsed(now) &&
		*s.ActiveUS >= s.OutsideUS && *s.ActiveUS-s.OutsideUS == s.WallUS-s.NonWorkUS
}

func sessionStats(ctx context.Context, fields map[string]json.RawMessage, read StatsReader, before int64) (json.RawMessage, *Error) {
	id := querySessionID(fields)
	params := StatsParams{SessionID: id, Before: before}
	if id == "" {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	for key, raw := range fields {
		switch key {
		case "session_id":
		case "page":
			if json.Unmarshal(raw, &params.Page) != nil || params.Page <= 0 {
				return nil, &Error{CodeInvalidParams, "Invalid params"}
			}
		case "stage":
			if json.Unmarshal(raw, &params.Stage) != nil || !slices.Contains(StatsStages[:], params.Stage) {
				return nil, &Error{CodeInvalidParams, "Invalid params"}
			}
		default:
			return nil, &Error{CodeInvalidParams, "Invalid params"}
		}
	}
	if read == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	result, err := read(ctx, params)
	return queryResult(result, err)
}

type StatsGroup struct {
	Truncated bool    `json:"truncated,omitempty"`
	Key       string  `json:"key"`
	Source    *Source `json:"source,omitempty"`
	ElapsedUS int64   `json:"elapsed_us"`
	Attempts  int     `json:"attempts"`
}

type StatsCounts struct {
	Attempts    int `json:"attempts"`
	Failures    int `json:"failures"`
	Cancelled   int `json:"cancelled"`
	Interrupted int `json:"interrupted"`
	Retries     int `json:"retries"`
	Requests    int `json:"requests"`
	Reviews     int `json:"reviews"`
	Findings    int `json:"findings"`
	Untimed     int `json:"untimed"`
}

type StatsDetail struct {
	Truncated      bool    `json:"truncated,omitempty"`
	EventID        int64   `json:"event_id"`
	Kind           string  `json:"kind"`
	RecordedAt     string  `json:"recorded_at"`
	Revision       int64   `json:"revision,omitempty"`
	TaskID         int64   `json:"task_id,omitempty"`
	StepID         int64   `json:"step_id,omitempty"`
	Stage          string  `json:"stage,omitempty"`
	Actor          string  `json:"actor,omitempty"`
	Source         *Source `json:"source,omitempty"`
	StartedAt      string  `json:"started_at,omitempty"`
	FinishedAt     string  `json:"finished_at,omitempty"`
	ObservedEnd    bool    `json:"observed_end,omitempty"`
	ElapsedUS      *int64  `json:"elapsed_us,omitempty"`
	Outcome        string  `json:"outcome,omitempty"`
	RetryOf        int64   `json:"retry_of,omitempty"`
	SupersededBy   int64   `json:"superseded_by,omitempty"`
	InvalidatedBy  int64   `json:"invalidated_by,omitempty"`
	FinishEventID  int64   `json:"finish_event_id,omitempty"`
	ReportEventID  int64   `json:"report_event_id,omitempty"`
	RegistrationID int64   `json:"registration_id,omitempty"`
	ReviewID       int64   `json:"review_id,omitempty"`
	Finding        int64   `json:"finding,omitempty"`
	Round          int64   `json:"round,omitempty"`
	TestingStepID  int64   `json:"testing_step_id,omitempty"`
}

var StatsStages = [...]string{"implementation", "focused_checks", "full_verification", "independent_review", "corrections", "transfer", "destination_testing", "unclassified"}
var StatsWaits = [...]string{"pauses", "blockers", "questions", "approval", "draft", "unknown"}

const StatsPageSize = 50
const StatsGroupLimit = 24
const StatsCommandLimit = 256
const StatsLabelLimit = 128

type StatsPage struct {
	Number   int64 `json:"number"`
	Total    int   `json:"total"`
	Omitted  int   `json:"omitted"`
	Previous int64 `json:"previous,omitempty"`
	Next     int64 `json:"next,omitempty"`
}

type StatsCommands struct {
	Scopes  []StatsCommand `json:"scopes"`
	Groups  []StatsCommand `json:"groups"`
	Total   int            `json:"total_groups"`
	Omitted int            `json:"omitted_groups"`
}

type StatsCommand struct {
	Scope           string `json:"scope"`
	Command         string `json:"command,omitempty"`
	Outcome         string `json:"outcome,omitempty"`
	Count           int    `json:"count"`
	ServerMS        int64  `json:"server_ms"`
	ClientMS        int64  `json:"client_ms"`
	ResponseBytes   int64  `json:"response_bytes"`
	UnknownDuration int    `json:"unknown_duration"`
	UnknownBytes    int    `json:"unknown_bytes"`
}

var StatsScopes = [...]string{"workflow", "retrospective", "after_finish", "retrospective_after_finish"}
