package rpc

import (
	"encoding/json"
	"reflect"
)

func (log *CommandLog) Add(call CommandCall) {
	log.Rows = append(log.Rows, call)
	totals := &log.Work
	if call.Retrospective || call.AfterFinish {
		totals = &log.Other
	}
	if totals.Count == 0 {
		totals.ByCommand = make(map[string]int)
		totals.ByOutcome = make(map[string]int)
	}
	totals.Count++
	totals.ByCommand[call.Command]++
	totals.ByOutcome[call.Outcome]++
	if call.DurationMS != nil {
		if call.Origin == "client" {
			totals.ClientMS += *call.DurationMS
		} else {
			totals.ServerMS += *call.DurationMS
		}
	}
	if call.ResponseBytes != nil {
		totals.ResponseBytes += *call.ResponseBytes
	}
}

func validCommands(raw json.RawMessage, log *CommandLog, task *int64) bool {
	fields := object(raw)
	if log.Rows == nil || !requiredValues(fields, "work", "other") {
		return false
	}
	for _, key := range []string{"work", "other"} {
		totals := object(fields[key])
		if !requiredValues(totals, "count", "server_ms", "client_ms", "response_bytes") || totals["by_command"] == nil || totals["by_outcome"] == nil {
			return false
		}
	}
	var rows []json.RawMessage
	if json.Unmarshal(fields["rows"], &rows) != nil || len(rows) != len(log.Rows) {
		return false
	}
	var prev int64
	var calculated CommandLog
	for i, call := range log.Rows {
		fields := object(rows[i])
		if !requiredValues(fields, "retrospective", "after_finish") || fields["response_bytes"] == nil || fields["duration_ms"] == nil || call.ID <= prev || task != nil && !sameTask(task, call.TaskID) {
			return false
		}
		prev = call.ID
		if !ValidActor(call.Command) || call.Actor != "" && !ValidActor(call.Actor) || call.ErrorCode != "" && !ValidActor(call.ErrorCode) || call.Origin != "server" && call.Origin != "client" {
			return false
		}
		for _, id := range []*int64{call.TaskID, call.StepID} {
			if id != nil && *id <= 0 {
				return false
			}
		}
		if call.DurationMS != nil && *call.DurationMS < 0 || call.ResponseBytes != nil && *call.ResponseBytes < 0 {
			return false
		}
		started, ok := parseStamp(call.Started)
		if !ok {
			return false
		}
		switch call.Outcome {
		case "running":
			if call.Finished != "" {
				return false
			}
		case "succeeded", "rejected", "failed", "interrupted":
			finished, ok := parseStamp(call.Finished)
			if !ok || finished.Before(started) {
				return false
			}
		default:
			return false
		}
		calculated.Add(call)
	}
	return reflect.DeepEqual(calculated.Work, log.Work) && reflect.DeepEqual(calculated.Other, log.Other)
}
