package rpc

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

const ContextViewLimit = 16 << 10

const namedStepsHeader = "Wip-Named-Steps"

type namedStepsKey struct{}

func SupportsNamedSteps(ctx context.Context) bool {
	return ctx.Value(namedStepsKey{}) == true
}

func ValidContextView(view string) bool {
	switch view {
	case "task", "verify", "review", "delivery":
		return true
	}
	return false
}

type ContextView struct {
	Delivery *ContextDelivery `json:"delivery,omitempty"`
	Review   *ContextReview   `json:"review,omitempty"`
	Verify   *ContextVerify   `json:"verify,omitempty"`
	Contract *ContextContract `json:"contract,omitempty"`
	Omitted  map[string]int   `json:"omitted,omitempty"`
	FollowUp []string         `json:"follow_up,omitempty"`
}

// Account for the delimiter, key and encoded value, including escapes.
func (v ContextView) Fits() bool {
	raw, err := json.Marshal(v)
	return err == nil && len(raw)+len(`,"view":`) <= ContextViewLimit
}

type ContextDelivery struct {
	Revision    int64               `json:"revision"`
	ReviewID    int64               `json:"review_id"`
	Destination string              `json:"destination"`
	Apply       ContextDeliveryTask `json:"apply"`
	Testing     ContextDeliveryTask `json:"testing"`
}

type ContextDeliveryTask struct {
	TaskID   int64            `json:"task_id"`
	Summary  string           `json:"summary"`
	Status   string           `json:"status"`
	Attempt  *ContextAttempt  `json:"attempt"`
	Previous []ContextAttempt `json:"previous"`
}

type ContextAttempt struct {
	StepID  int64  `json:"step_id"`
	Actor   string `json:"actor"`
	Outcome string `json:"outcome,omitempty"`
}

type ContextReview struct {
	Source       *Source          `json:"source,omitempty"`
	Revision     int64            `json:"revision"`
	Target       int64            `json:"target,omitempty"`
	RequestID    int64            `json:"request_id,omitempty"`
	DecisionID   int64            `json:"decision_id,omitempty"`
	Decision     string           `json:"decision,omitempty"`
	Current      bool             `json:"current"`
	Round        *ContextMarker   `json:"round,omitempty"`
	Findings     []ContextFinding `json:"findings"`
	Verification []int64          `json:"verification"`
}

type ContextMarker struct {
	TaskID     int64          `json:"task_id"`
	Summary    string         `json:"summary"`
	Status     string         `json:"status"`
	Superseded bool           `json:"superseded,omitempty"`
	Attempt    *ReviewAttempt `json:"attempt,omitempty"`
}

type ContextFinding struct {
	Number  int64          `json:"number"`
	Text    string         `json:"text"`
	Marker  *ContextMarker `json:"marker,omitempty"`
	EventID int64          `json:"event_id,omitempty"`
	Outcome string         `json:"outcome,omitempty"`
}

type ContextVerify struct {
	NamedSteps *ContextNamedSteps `json:"named_steps,omitempty"`
	Revision   int64              `json:"revision"`
	TaskID     int64              `json:"task_id,omitempty"`
	Session    []ContextCheck     `json:"session"`
	Task       []ContextCheck     `json:"task"`
}

type ContextNamedSteps struct {
	Open   []ContextNamedStep `json:"open"`
	Recent []ContextNamedStep `json:"recent"`
}

type ContextNamedStep struct {
	StepID  int64  `json:"step_id"`
	Name    string `json:"name"`
	TaskID  *int64 `json:"task_id"`
	State   string `json:"state"`
	Outcome string `json:"outcome,omitempty"`
}

type ContextCheck struct {
	Name     string `json:"name"`
	Position int    `json:"position"`
	EventID  int64  `json:"event_id,omitempty"`
	Outcome  string `json:"outcome"`
}

type ContextContract struct {
	TaskID             int64    `json:"task_id"`
	Revision           int64    `json:"revision"`
	Details            string   `json:"details"`
	SharedRequirements []Rule   `json:"shared_requirements"`
	Requirements       []Rule   `json:"requirements"`
	Requires           []int64  `json:"requires"`
	UnmetPrerequisites []int64  `json:"unmet_prerequisites"`
	Criteria           []Rule   `json:"criteria"`
	Examples           *string  `json:"examples"`
	Checks             []string `json:"checks"`
	SessionChecks      []string `json:"session_checks"`
	Handoff            *Handoff `json:"handoff"`
}

func (result SessionContext) validView(raw json.RawMessage, requested string) bool {
	fields := object(raw)
	if requested == "" {
		return fields["view"] == nil
	}
	view := result.View
	if view == nil || !view.Fits() || len(fields["view"])+len(`,"view":`) > ContextViewLimit {
		return false
	}
	extra := object(fields["view"])
	if result.Approval == nil || *result.Approval != "approved" {
		return len(extra) == 0
	}
	for key, count := range view.Omitted {
		if count <= 0 || key == "" {
			return false
		}
	}
	if (len(view.Omitted) == 0) != (len(view.FollowUp) == 0) {
		return false
	}
	if requested == "delivery" {
		return view.Contract == nil && view.Review == nil && view.Verify == nil && result.validDelivery(extra["delivery"])
	}
	if view.Delivery != nil {
		return false
	}
	if requested == "review" {
		return view.Contract == nil && view.Verify == nil && result.validReview(extra["review"])
	}
	if view.Review != nil {
		return false
	}
	if requested == "verify" {
		return view.Contract == nil && result.validVerify(extra["verify"])
	}
	if requested == "task" && result.Task != nil {
		if view.Verify != nil {
			return false
		}
		c := view.Contract
		if c == nil || c.TaskID != result.Task.TaskID || c.Revision != *result.Revision {
			return false
		}
		values := object(extra["contract"])
		if !requiredValues(values, "task_id", "revision", "details", "shared_requirements", "requirements", "requires", "unmet_prerequisites", "criteria", "checks", "session_checks") || values["examples"] == nil || values["handoff"] == nil {
			return false
		}
		for key, count := range view.Omitted {
			switch key {
			case "details", "examples", "handoff":
				if count != 1 || key == "details" && c.Details != "" || key == "examples" && c.Examples != nil || key == "handoff" && c.Handoff != nil {
					return false
				}
			case "requires", "unmet_prerequisites", "shared_requirements", "requirements", "criteria", "checks", "session_checks":
			default:
				return false
			}
		}
		for _, rules := range [][]Rule{c.SharedRequirements, c.Requirements, c.Criteria} {
			for _, rule := range rules {
				if rule.ID <= 0 || rule.Text == "" {
					return false
				}
			}
		}
		if c.Handoff != nil && !c.Handoff.valid() {
			return false
		}
		for _, ids := range [][]int64{c.Requires, c.UnmetPrerequisites} {
			for i, id := range ids {
				if id <= 0 || i > 0 && id <= ids[i-1] {
					return false
				}
			}
		}
		for _, names := range [][]string{c.Checks, c.SessionChecks} {
			for _, name := range names {
				if name == "" {
					return false
				}
			}
		}
		if len(c.UnmetPrerequisites)+view.Omitted["unmet_prerequisites"] != len(result.Task.UnmetPrerequisites)+result.Task.OmittedPrerequisites || !slices.Equal(c.UnmetPrerequisites[:min(len(c.UnmetPrerequisites), 3)], result.Task.UnmetPrerequisites[:min(len(c.UnmetPrerequisites), len(result.Task.UnmetPrerequisites))]) {
			return false
		}
		if view.Omitted["requires"] == 0 {
			for _, id := range c.UnmetPrerequisites {
				if !slices.Contains(c.Requires, id) {
					return false
				}
			}
		}
		return true
	}
	return len(extra) == 0
}

func (result SessionContext) validVerify(raw json.RawMessage) bool {
	v := result.View.Verify
	values := object(raw)
	if v == nil || v.Revision != *result.Revision || !requiredValues(values, "revision", "session", "task") {
		return false
	}
	if values["named_steps"] != nil && !result.validNamedSteps(values["named_steps"]) {
		return false
	}
	if result.Task == nil && (v.TaskID != 0 || len(v.Task) > 0 || result.View.Omitted["task"] > 0) || result.Task != nil && result.Task.TaskID != v.TaskID {
		return false
	}
	for key := range result.View.Omitted {
		switch key {
		case "task", "session":
		case "named_steps.open", "named_steps.recent":
			if v.NamedSteps == nil {
				return false
			}
		default:
			return false
		}
	}
	if len(v.Session)+result.View.Omitted["session"] != result.Checks.Required {
		return false
	}
	for _, items := range [][]ContextCheck{v.Session, v.Task} {
		seen := map[string]bool{}
		previous := 0
		for _, item := range items {
			if item.Name == "" || seen[item.Name] || item.Position <= previous || item.EventID < 0 || (item.EventID == 0) != (item.Outcome == "missing") {
				return false
			}
			switch item.Outcome {
			case "passed", "failed", "invalidated", "missing":
			default:
				return false
			}
			seen[item.Name] = true
			previous = item.Position
		}
	}
	pending := 0
	for _, check := range v.Session {
		if check.Outcome == "passed" {
			continue
		}
		pending++
		first := result.Checks.First
		if pending == 1 && (first == nil || check.Position != first.Position || check.Outcome != first.Outcome || (!slices.Contains(result.Truncated, "checks.first.name") && check.Name != first.Name)) {
			return false
		}
	}
	return pending <= result.Checks.Pending && pending+result.View.Omitted["session"] >= result.Checks.Pending
}

func (result SessionContext) validNamedSteps(raw json.RawMessage) bool {
	view := result.View
	steps := view.Verify.NamedSteps
	fields := object(raw)
	if steps == nil || !requiredValues(fields, "open", "recent") {
		return false
	}
	if view.Omitted["named_steps.open"] > 0 || view.Omitted["named_steps.recent"] > 0 {
		history := fmt.Sprintf("wip session-history --session-id %s --json", result.SessionID)
		if !slices.Contains(view.FollowUp, history) {
			return false
		}
	}
	seen := map[int64]bool{}
	for _, claim := range result.Claims {
		seen[claim.StepID] = true
	}
	if task := result.Task; task != nil {
		if task.Claim != nil {
			seen[task.Claim.StepID] = true
		}
		if task.ReviewAttempt != nil {
			seen[task.ReviewAttempt.StepID] = true
		}
		if task.Testing != nil && task.Testing.Attempt != nil {
			seen[task.Testing.Attempt.StepID] = true
		}
	}
	if task := result.TestingTask; task != nil && task.Testing.Attempt != nil {
		seen[task.Testing.Attempt.StepID] = true
	}
	if task := result.DeliveryTask; task != nil && task.Delivery != nil {
		seen[task.Delivery.StepID] = true
	}
	for _, key := range []string{"open", "recent"} {
		list := steps.Open
		if key == "recent" {
			list = steps.Recent
		}
		var rows []json.RawMessage
		if json.Unmarshal(fields[key], &rows) != nil || len(rows) != len(list) {
			return false
		}
		for i, step := range list {
			row := object(rows[i])
			if step.StepID <= 0 || seen[step.StepID] || !ValidStepName(step.Name) || row["task_id"] == nil || step.TaskID != nil && *step.TaskID <= 0 {
				return false
			}
			seen[step.StepID] = true
			if key == "open" {
				if step.State != "open" || row["outcome"] != nil || i > 0 && step.StepID >= list[i-1].StepID {
					return false
				}
			} else if step.State != "finished" || !ValidOutcome(step.Outcome) {
				return false
			}
		}
	}
	return true
}

func (result SessionContext) validReview(raw json.RawMessage) bool {
	review := result.View.Review
	if review == nil || review.Revision != *result.Revision || !requiredValues(object(raw), "revision", "current", "findings", "verification") {
		return false
	}
	if result.Action == "task-review" && (result.TaskID == nil || review.Target != *result.TaskID || review.RequestID <= 0) {
		return false
	}
	if review.Source != nil && (review.Source.Digest == "" || review.Source.Revision == "") || review.RequestID != 0 && review.Source == nil && result.View.Omitted["source"] == 0 {
		return false
	}
	if review.Target < 0 || review.RequestID < 0 || review.DecisionID < 0 || (review.Target == 0) != (review.RequestID == 0) && review.DecisionID != 0 || (review.DecisionID == 0) != (review.Decision == "") {
		return false
	}
	switch review.Decision {
	case "":
		if len(review.Findings) > 0 || result.View.Omitted["findings"] != 0 {
			return false
		}
	case "approved":
	// Legacy approvals can carry informational findings without a correction batch.
	case "changes_requested":
		if len(review.Findings) == 0 && result.View.Omitted["findings"] == 0 {
			return false
		}
	default:
		return false
	}
	for key, count := range result.View.Omitted {
		if key == "source" && count == 1 && review.Source == nil {
			continue
		}
		if key != "findings" && key != "verification" && (key != "round" || count != 1 || review.Round != nil) {
			return false
		}
	}
	if review.Round != nil && (!review.Round.validMarker(false) || !result.matchesMarker(review.Round, 0)) {
		return false
	}
	found := review.Round != nil && review.Round.TaskID == result.ReviewTaskID
	seen := map[int64]bool{}
	for _, finding := range review.Findings {
		if finding.Number <= 0 || finding.Text == "" || seen[finding.Number] || finding.EventID < 0 || (finding.EventID == 0) != (finding.Outcome == "") || finding.Outcome != "" && finding.Outcome != "passed" && finding.Outcome != "failed" {
			return false
		}
		seen[finding.Number] = true
		if review.Decision == "approved" && (finding.Marker != nil || finding.EventID != 0) {
			return false
		}
		if finding.Marker != nil {
			if !finding.Marker.validMarker(true) || !result.matchesMarker(finding.Marker, finding.Number) {
				return false
			}
			if finding.Marker.TaskID == result.ReviewTaskID {
				found = true
			}
		}
	}
	for _, id := range review.Verification {
		if id <= 0 {
			return false
		}
	}
	return result.ReviewTaskID == 0 || found || result.View.Omitted["findings"] > 0 || result.View.Omitted["round"] > 0
}

func (result SessionContext) matchesMarker(marker *ContextMarker, finding int64) bool {
	task := result.Task
	if task == nil || task.TaskID != marker.TaskID {
		return true
	}
	review := result.View.Review
	if !task.ReviewTask || task.ReviewTarget != review.Target || task.Finding != finding || task.Status != marker.Status || task.ReviewSuperseded != marker.Superseded {
		return false
	}
	if (finding != 0 || task.ReviewID != 0) && task.ReviewID != review.DecisionID {
		return false
	}
	if !slices.Contains(result.Truncated, "task.summary") && marker.Summary != task.Summary {
		return false
	}
	if task.ReviewAttempt == nil || marker.Attempt == nil {
		return task.ReviewAttempt == nil && marker.Attempt == nil
	}
	return *task.ReviewAttempt == *marker.Attempt
}

func (m ContextMarker) validMarker(fix bool) bool {
	if m.TaskID <= 0 || m.Summary == "" || m.Superseded && m.Status != "closed" {
		return false
	}
	switch m.Status {
	case "open", "closed", "active":
	default:
		return false
	}
	if m.Attempt == nil {
		return m.Status != "active"
	}
	return m.Attempt.valid(m.Status, fix)
}

func (result SessionContext) validDelivery(raw json.RawMessage) bool {
	d := result.View.Delivery
	if d == nil {
		return result.DeliveryTask == nil && result.View.Omitted == nil && result.View.FollowUp == nil
	}
	if result.Source == nil || d.Revision != *result.Revision || d.ReviewID <= 0 || d.Apply.TaskID == d.Testing.TaskID || !requiredValues(object(raw), "revision", "review_id", "destination", "apply", "testing") {
		return false
	}
	if result.View.Omitted["destination"] == 0 && !ValidActor(d.Destination) || result.View.Omitted["destination"] != 0 && d.Destination != "" {
		return false
	}
	for key, count := range result.View.Omitted {
		switch key {
		case "destination", "apply.attempt", "testing.attempt":
			if count != 1 {
				return false
			}
		case "apply.previous", "testing.previous":
		default:
			return false
		}
	}
	if (d.Apply.Status == "closed") == (d.Testing.Status == "blocked") || d.Apply.Status == "blocked" {
		return false
	}
	if result.DeliveryTask == nil && d.Testing.Status != "closed" {
		return false
	}
	for _, scope := range []string{"apply", "testing"} {
		item := d.Apply
		if scope == "testing" {
			item = d.Testing
		}
		values := object(object(raw)[scope])
		if item.TaskID <= 0 || item.Summary == "" || !requiredValues(values, "task_id", "summary", "status", "previous") || values["attempt"] == nil {
			return false
		}
		a := item.Attempt
		omitted := result.View.Omitted[scope+".attempt"] != 0
		if a == nil {
			if !omitted && (item.Status == "active" || item.Status == "closed" || len(item.Previous) > 0 || result.View.Omitted[scope+".previous"] > 0) {
				return false
			}
		} else if omitted || a.StepID <= 0 || !ValidActor(a.Actor) || (a.Outcome == "") != (item.Status == "active") || a.Outcome != "" && !ValidOutcome(a.Outcome) || (a.Outcome == "succeeded") != (item.Status == "closed") {
			return false
		}
		if item.Status != "active" && item.Status != "closed" && item.Status != "open" && item.Status != "blocked" {
			return false
		}
		if item.Status == "blocked" && (a != nil || omitted) {
			return false
		}
		for i, previous := range item.Previous {
			if previous.StepID <= 0 || !ValidActor(previous.Actor) || !ValidOutcome(previous.Outcome) || previous.Outcome == "succeeded" || i > 0 && previous.StepID >= item.Previous[i-1].StepID || a != nil && previous.StepID >= a.StepID {
				return false
			}
		}
		if current := result.DeliveryTask; current != nil && current.TaskID == item.TaskID {
			latest := current.Delivery
			if current.Status != item.Status || current.Summary != item.Summary || latest.ReviewID != d.ReviewID || result.View.Omitted["destination"] == 0 && !slices.Contains(result.Truncated, "delivery_task.destination") && latest.Destination != d.Destination {
				return false
			}
			if !omitted && (a == nil && latest.StepID != 0 || a != nil && (latest.StepID != a.StepID || latest.Outcome != a.Outcome || !slices.Contains(result.Truncated, "delivery_task.actor") && latest.Actor != a.Actor)) {
				return false
			}
		}
	}
	return result.DeliveryTask == nil || result.DeliveryTask.TaskID == d.Apply.TaskID || result.DeliveryTask.TaskID == d.Testing.TaskID
}
