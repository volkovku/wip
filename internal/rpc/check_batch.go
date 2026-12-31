package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"time"
	"uuid"
)

const CheckBatchLimit = 1 << 20
const CheckBatchCount = 64
const CheckBatchResultLimit = 16 << 10

type CheckBatchItem struct {
	CheckSummary
	StartedAt string    `json:"started_at"`
	Command   *string   `json:"command,omitempty"`
	Notes     *string   `json:"notes,omitempty"`
	Evidence  *[]string `json:"evidence,omitempty"`
}

type CheckBatch struct {
	Key            string           `json:"key"`
	Revision       int64            `json:"revision"`
	SourceRevision string           `json:"source_revision"`
	SourceDigest   string           `json:"source_digest"`
	TestingStepID  int64            `json:"testing_step_id,omitempty"`
	Reports        []CheckBatchItem `json:"reports"`
}

type CheckBatchParams struct {
	SessionID string     `json:"session_id"`
	TaskID    *int64     `json:"task_id,omitempty"`
	IfVersion *int64     `json:"if_version,omitempty"`
	Report    CheckBatch `json:"report"`
}

type CheckBatchReference struct {
	Position int    `json:"position"`
	EventID  int64  `json:"event_id"`
	StepID   *int64 `json:"step_id,omitempty"`
	Outcome  string `json:"outcome"`
}

type CheckBatchResult struct {
	StartResult
	Revision int64                 `json:"revision"`
	TaskID   *int64                `json:"task_id,omitempty"`
	Version  *int64                `json:"version,omitempty"`
	Items    []CheckBatchReference `json:"items"`
}

type CheckBatchWriter func(context.Context, CheckBatchParams, time.Time, json.RawMessage) (json.RawMessage, bool, error)

var ErrBatchConflict = errors.New("check batch conflict. Use a new key for a new attempt")
var ErrInvalidBatch = errors.New("invalid check batch")

// BatchItemError deliberately includes no submitted values.
type BatchItemError struct {
	Position int
	Reason   string
}

func (e *BatchItemError) Error() string {
	return fmt.Sprintf("check batch item %d: %s", e.Position, e.Reason)
}

func ParseCheckBatch(raw []byte) (CheckBatch, error) {
	if len(raw) > CheckBatchLimit {
		return CheckBatch{}, ErrInvalidBatch
	}
	fields := object(raw)
	if (len(fields) != 5 && len(fields) != 6) || !requiredValues(fields, "key", "revision", "source_revision", "source_digest", "reports") {
		return CheckBatch{}, ErrInvalidBatch
	}
	var batch CheckBatch
	if len(fields) == 6 {
		step := positiveID(fields["testing_step_id"])
		if step == nil {
			return CheckBatch{}, ErrInvalidBatch
		}
		batch.TestingStepID = *step
	}
	if jsonv2.Unmarshal(fields["key"], &batch.Key) != nil || jsonv2.Unmarshal(fields["revision"], &batch.Revision) != nil || jsonv2.Unmarshal(fields["source_revision"], &batch.SourceRevision) != nil || jsonv2.Unmarshal(fields["source_digest"], &batch.SourceDigest) != nil || batch.Revision <= 0 || !checkpointText(batch.Key) || !checkpointText(batch.SourceRevision) || !checkpointText(batch.SourceDigest) {
		return CheckBatch{}, ErrInvalidBatch
	}

	// Decode one item at a time so nested duplicates have a position and
	// an oversized array cannot allocate an unbounded slice of reports.
	decoder := json.NewDecoder(bytes.NewReader(fields["reports"]))
	if token, err := decoder.Token(); err != nil || token != json.Delim('[') {
		return CheckBatch{}, ErrInvalidBatch
	}
	for decoder.More() {
		if len(batch.Reports) == CheckBatchCount {
			return CheckBatch{}, ErrInvalidBatch
		}
		var rawItem json.RawMessage
		var item CheckBatchItem
		if decoder.Decode(&rawItem) != nil || jsonv2.Unmarshal(rawItem, &item, jsonv2.RejectUnknownMembers(true)) != nil {
			return CheckBatch{}, &BatchItemError{len(batch.Reports) + 1, "invalid check report"}
		}
		if _, err := validateCheck(rawItem, item.check(batch)); err != nil {
			return CheckBatch{}, &BatchItemError{len(batch.Reports) + 1, "invalid check report"}
		}
		batch.Reports = append(batch.Reports, item)
	}
	if len(batch.Reports) == 0 {
		return CheckBatch{}, ErrInvalidBatch
	}
	return batch, nil
}

func (item CheckBatchItem) check(batch CheckBatch) CheckReport {
	return CheckReport{TestingStepID: batch.TestingStepID, CheckSummary: item.CheckSummary, Revision: batch.Revision, SourceRevision: &batch.SourceRevision, SourceDigest: &batch.SourceDigest, StartedAt: item.StartedAt, Command: item.Command, Notes: item.Notes, Evidence: item.Evidence}
}

func (item CheckBatchItem) Report(batch CheckBatch) CheckReport {
	start, _ := checkTime(item.StartedAt)
	finish, _ := checkTime(item.FinishedAt)
	report := item.check(batch)
	report.StartedAt = start.Format(time.RFC3339Nano)
	report.FinishedAt = finish.Format(time.RFC3339Nano)
	return report
}

func SubmitCheckBatch(ctx context.Context, endpoint, credential string, params CheckBatchParams) (CheckBatchResult, error) {
	session, err := uuid.Parse(params.SessionID)
	if err != nil || (params.TaskID == nil) != (params.IfVersion == nil) ||
		params.TaskID != nil && (*params.TaskID <= 0 || *params.IfVersion <= 0 || params.Report.TestingStepID != 0) ||
		params.Report.TestingStepID < 0 || len(params.Report.Reports) == 0 || len(params.Report.Reports) > CheckBatchCount {
		return CheckBatchResult{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, "check.batch", params)
	if err != nil {
		return CheckBatchResult{}, err
	}
	var result CheckBatchResult
	if len(raw) > CheckBatchResultLimit || jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || result.SessionID != session.String() || !validProjectID(result.ProjectID) || result.Revision != params.Report.Revision || !sameTask(params.TaskID, result.TaskID) || len(result.Items) != len(params.Report.Reports) {
		return CheckBatchResult{}, ErrProtocol
	}
	fields := object(raw)
	if params.TaskID == nil && (fields["task_id"] != nil || fields["version"] != nil) || params.TaskID != nil && (result.Version == nil || *result.Version != result.Items[len(result.Items)-1].EventID) {
		return CheckBatchResult{}, ErrProtocol
	}
	var items []json.RawMessage
	if json.Unmarshal(fields["items"], &items) != nil {
		return CheckBatchResult{}, ErrProtocol
	}
	var event, step int64
	if params.IfVersion != nil {
		event = *params.IfVersion
	}
	for i, item := range result.Items {
		if item.Position != i+1 || item.Outcome != params.Report.Reports[i].Outcome || item.EventID <= event {
			return CheckBatchResult{}, ErrProtocol
		}
		event = item.EventID
		if item.Outcome == "invalidated" {
			if object(items[i])["step_id"] != nil {
				return CheckBatchResult{}, ErrProtocol
			}
		} else {
			if item.StepID == nil || *item.StepID <= step {
				return CheckBatchResult{}, ErrProtocol
			}
			step = *item.StepID
		}
	}
	return result, nil
}

func checkBatch(ctx context.Context, fields map[string]json.RawMessage, write CheckBatchWriter, started time.Time, id json.RawMessage) (json.RawMessage, *Error, bool) {
	session := querySessionID(fields)
	invalid := &Error{CodeInvalidParams, "invalid check batch scope"}
	if session == "" {
		return nil, invalid, false
	}
	params := CheckBatchParams{SessionID: session}
	if len(fields) != 2 || fields["task_id"] != nil || fields["if_version"] != nil {
		if len(fields) != 4 {
			return nil, invalid, false
		}
		params.TaskID = queryTaskID(fields)
		params.IfVersion = positiveID(fields["if_version"])
		if params.TaskID == nil || params.IfVersion == nil {
			return nil, invalid, false
		}
	}
	report, err := ParseCheckBatch(fields["report"])
	if err != nil {
		return nil, &Error{CodeInvalidParams, err.Error()}, false
	}
	if write == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}, false
	}
	if params.TaskID != nil && report.TestingStepID != 0 {
		return nil, invalid, false
	}
	params.Report = report
	data, changed, err := write(ctx, params, started, id)
	var item *BatchItemError
	if errors.As(err, &item) {
		return nil, &Error{CodeInvalidParams, item.Error()}, false
	}
	if errors.Is(err, ErrBatchConflict) {
		return nil, &Error{CodeBatchConflict, err.Error()}, false
	}
	if errors.Is(err, ErrInvalidBatch) {
		return nil, &Error{CodeInvalidParams, err.Error()}, false
	}
	result, rejection := stepResult(data, err)
	return result, rejection, changed
}
