package rpc

import (
	"encoding/json"
	"slices"
)

func (s SessionStats) validSummary(fields map[string]json.RawMessage, params StatsParams) bool {
	if fields["usage"] != nil {
		if s.Usage == nil || !s.Usage.valid() || s.Usage.Totals.Requests == 0 && s.Usage.Totals.Gaps == 0 {
			return false
		}
	}
	if !requiredValues(fields, "overlap_us", "actor_total", "source_total", "page", "commands", "counts", "details", "stages", "waits", "actors", "sources") ||
		s.Stage != params.Stage || s.Page.Number != max(1, params.Page) || s.Page.Total < 0 || s.Page.Omitted != s.Page.Total-len(s.Details) || s.Details == nil || len(s.Details) > StatsPageSize ||
		!requiredValues(object(fields["page"]), "number", "total", "omitted") || !requiredValues(object(fields["counts"]), "attempts", "failures", "cancelled", "interrupted", "retries", "requests", "reviews", "findings", "untimed") {
		return false
	}
	last := max(1, 1+int64(s.Page.Total-1)/StatsPageSize)
	if s.Page.Number <= last && len(s.Details) != min(StatsPageSize, s.Page.Total-int(s.Page.Number-1)*StatsPageSize) || s.Page.Number > last && len(s.Details) != 0 ||
		s.Page.Previous != min(last, s.Page.Number-1) || s.Page.Number < last && s.Page.Next != s.Page.Number+1 || s.Page.Number >= last && s.Page.Next != 0 {
		return false
	}
	if len(s.Stages) != len(StatsStages) || len(s.Waits) != len(StatsWaits) || s.Actors == nil || s.Sources == nil || len(s.Actors) != min(s.ActorTotal, StatsGroupLimit) || len(s.Sources) != min(s.SourceTotal, StatsGroupLimit) {
		return false
	}
	c := s.Counts
	if c.Attempts < 0 || c.Failures < 0 || c.Cancelled < 0 || c.Interrupted < 0 || c.Retries < 0 || c.Requests < 0 || c.Reviews < 0 || c.Findings < 0 || c.Untimed < 0 || c.Untimed > c.Reviews || c.Retries > c.Attempts || c.Failures+c.Cancelled+c.Interrupted > c.Attempts {
		return false
	}
	if s.Coverage == "partial" && c.Untimed == 0 || s.Coverage == "measured" && c.Untimed != 0 || s.OverlapUS < 0 {
		return false
	}
	var elapsed, wait int64
	var attempts int
	for i, group := range s.Stages {
		if group.Key != StatsStages[i] || group.ElapsedUS < 0 || group.Attempts < 0 {
			return false
		}
		elapsed += group.ElapsedUS
		attempts += group.Attempts
	}
	for i, group := range s.Waits {
		if group.Key != StatsWaits[i] || group.ElapsedUS < 0 || group.Attempts != 0 {
			return false
		}
		wait += group.ElapsedUS
	}
	if attempts != c.Attempts || wait != s.NonWorkUS || s.ActiveUS != nil && elapsed-s.OverlapUS != *s.ActiveUS || s.ActiveUS == nil && (elapsed != 0 || s.OverlapUS != 0) {
		return false
	}
	for key, groups := range map[string][]StatsGroup{"actors": s.Actors, "sources": s.Sources, "stages": s.Stages, "waits": s.Waits} {
		var raw []json.RawMessage
		if json.Unmarshal(fields[key], &raw) != nil || len(groups) != len(raw) {
			return false
		}
		for i, group := range groups {
			if !requiredValues(object(raw[i]), "key", "elapsed_us", "attempts") || group.ElapsedUS < 0 || group.Attempts < 0 || !validStatsLabels(group.Key, group.Source) {
				return false
			}
		}
	}
	var details []json.RawMessage
	if json.Unmarshal(fields["details"], &details) != nil || len(details) != len(s.Details) {
		return false
	}
	var prev int64
	for i, d := range s.Details {
		_, ok := parseStamp(d.RecordedAt)
		if !ok || d.EventID <= prev || d.Kind == "" || d.Stage != "" && !slices.Contains(StatsStages[:], d.Stage) || s.Stage != "" && s.Stage != d.Stage || d.ElapsedUS != nil && *d.ElapsedUS < 0 || !validStatsLabels(d.Actor, d.Source) {
			return false
		}
		if !d.validDetail(object(details[i])) {
			return false
		}
		prev = d.EventID
	}
	return s.Commands.valid(fields["commands"])
}

func validStatsLabels(actor string, source *Source) bool {
	return len(actor) <= StatsLabelLimit && (source == nil || source.Revision != "" && source.Digest != "" && len(source.Revision) <= StatsLabelLimit && len(source.Digest) <= StatsLabelLimit)
}

func (c StatsCommands) valid(raw json.RawMessage) bool {
	fields := object(raw)
	if !requiredValues(fields, "scopes", "groups", "total_groups", "omitted_groups") || len(c.Scopes) != len(StatsScopes) || c.Groups == nil || c.Total < 0 || len(c.Groups) != min(c.Total, StatsCommandLimit) || c.Omitted != c.Total-len(c.Groups) {
		return false
	}
	for key, groups := range map[string][]StatsCommand{"scopes": c.Scopes, "groups": c.Groups} {
		var items []json.RawMessage
		if json.Unmarshal(fields[key], &items) != nil || len(items) != len(groups) {
			return false
		}
		for i, g := range groups {
			if !requiredValues(object(items[i]), "scope", "count", "server_ms", "client_ms", "response_bytes", "unknown_duration", "unknown_bytes") || g.Count < 0 || g.ServerMS < 0 || g.ClientMS < 0 || g.ResponseBytes < 0 || g.UnknownDuration < 0 || g.UnknownBytes < 0 || g.UnknownDuration > g.Count || g.UnknownBytes > g.Count {
				return false
			}
			if key == "scopes" {
				if g.Scope != StatsScopes[i] || g.Command != "" || g.Outcome != "" {
					return false
				}
			} else if !slices.Contains(StatsScopes[:], g.Scope) || g.Command == "" || g.Count == 0 || !slices.Contains([]string{"running", "succeeded", "rejected", "failed", "interrupted"}, g.Outcome) {
				return false
			}
		}
	}
	return true
}

func (d StatsDetail) validDetail(fields map[string]json.RawMessage) bool {
	for key, id := range map[string]int64{
		"revision": d.Revision, "task_id": d.TaskID, "step_id": d.StepID,
		"retry_of": d.RetryOf, "superseded_by": d.SupersededBy, "invalidated_by": d.InvalidatedBy,
		"finish_event_id": d.FinishEventID, "report_event_id": d.ReportEventID, "registration_id": d.RegistrationID,
		"review_id": d.ReviewID, "finding": d.Finding, "round": d.Round, "testing_step_id": d.TestingStepID,
	} {
		if fields[key] != nil && id <= 0 {
			return false
		}
	}
	if d.RetryOf >= d.EventID || d.RegistrationID >= d.EventID || d.SupersededBy != 0 && d.SupersededBy <= d.EventID ||
		d.InvalidatedBy != 0 && d.InvalidatedBy <= d.EventID || d.FinishEventID != 0 && d.FinishEventID <= d.EventID ||
		d.ReportEventID != 0 && d.ReportEventID <= d.EventID || d.ObservedEnd && d.Outcome != "interrupted" {
		return false
	}
	if d.Kind != "step-started" && (d.FinishEventID != 0 || d.ReportEventID != 0) {
		return false
	}
	if d.StartedAt != "" {
		start, ok := parseStamp(d.StartedAt)
		if !ok {
			return false
		}
		if d.FinishedAt != "" {
			end, ok := parseStamp(d.FinishedAt)
			if !ok || end.Before(start) {
				return false
			}
		}
	} else if d.FinishedAt != "" {
		return false
	}
	switch d.Kind {
	case "step-started":
		return d.StepID > 0 && d.StartedAt != "" && d.Stage != "" && d.ElapsedUS != nil &&
			(d.Outcome == "running" && d.FinishedAt == "" || ValidOutcome(d.Outcome) && d.FinishedAt != "")
	case "step-finished":
		return d.StepID > 0 && d.StartedAt != "" && d.FinishedAt != "" && d.ElapsedUS == nil && d.Stage == "" &&
			ValidOutcome(d.Outcome) && d.ObservedEnd == (d.Outcome == "interrupted")
	case "task-check", "session-verify":
		if (d.Kind == "task-check") != (d.TaskID > 0) || d.Revision == 0 {
			return false
		}
		if d.Outcome == "invalidated" {
			return d.StepID == 0 && d.ElapsedUS == nil && d.Stage == ""
		}
		return d.StepID > 0 && d.StartedAt != "" && d.FinishedAt != "" && d.ElapsedUS != nil && (d.Outcome == "passed" || d.Outcome == "failed")
	case "correction-check":
		return d.StepID == 0 && d.ReviewID > 0 && d.Finding > 0 && d.StartedAt != "" && d.FinishedAt != "" && (d.Outcome == "passed" || d.Outcome == "failed")
	case "task-review", "session-review":
		return d.StepID == 0 && (d.Kind == "task-review") == (d.TaskID > 0) &&
			(d.Outcome == "approved" || d.Outcome == "changes_requested" || d.Kind == "task-review" && d.Outcome == "")
	default:
		return d.StepID == 0 && d.Outcome == "" && d.StartedAt == "" && d.ElapsedUS == nil
	}
}
