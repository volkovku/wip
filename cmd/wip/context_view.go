package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
)

func writeContextView(text *strings.Builder, view *rpc.ContextView) {
	if view == nil {
		return
	}
	if c := view.Contract; c != nil {
		fmt.Fprintf(text, "Contract · task #%d · revision %d\n", c.TaskID, c.Revision)
		if c.Details != "" {
			fmt.Fprintln(text, "Details", cli.TerminalText(c.Details))
		}
		if len(c.Requires) > 0 {
			fmt.Fprintln(text, "Requires", c.Requires)
		}
		if len(c.UnmetPrerequisites) > 0 {
			fmt.Fprintln(text, "Unmet", c.UnmetPrerequisites)
		}
		for _, r := range c.SharedRequirements {
			fmt.Fprintf(text, "Shared requirement #%d · %s\n", r.ID, cli.TerminalText(r.Text))
		}
		for _, r := range c.Requirements {
			fmt.Fprintf(text, "Requirement #%d · %s\n", r.ID, cli.TerminalText(r.Text))
		}
		for _, r := range c.Criteria {
			fmt.Fprintf(text, "Criterion #%d · %s\n", r.ID, cli.TerminalText(r.Text))
		}
		if c.Examples != nil {
			fmt.Fprintln(text, "Examples", cli.TerminalText(*c.Examples))
		}
		for _, check := range c.Checks {
			fmt.Fprintln(text, "Task check", cli.TerminalText(check))
		}
		for _, check := range c.SessionChecks {
			fmt.Fprintln(text, "Session check", cli.TerminalText(check))
		}
		if h := c.Handoff; h != nil {
			fmt.Fprintln(text, "Handoff", cli.TerminalText(h.Reporter))
			for _, item := range h.Done {
				fmt.Fprintln(text, "Done", cli.TerminalText(item))
			}
			for _, item := range h.Remaining {
				fmt.Fprintln(text, "Remaining", cli.TerminalText(item))
			}
			for _, item := range h.Decisions {
				fmt.Fprintln(text, "Decision", cli.TerminalText(item))
			}
			for _, item := range h.Uncertainties {
				fmt.Fprintln(text, "Uncertainty", cli.TerminalText(item))
			}
		}
	}
	if d := view.Delivery; d != nil {
		fmt.Fprintf(text, "Delivery · revision %d · decision #%d · %s\n", d.Revision, d.ReviewID, cli.TerminalText(d.Destination))
		for _, task := range []rpc.ContextDeliveryTask{d.Apply, d.Testing} {
			fmt.Fprintf(text, "Task #%d · %s · %s\n", task.TaskID, cli.TerminalText(task.Summary), task.Status)
			if task.Attempt != nil {
				writeContextAttempt(text, "Latest", *task.Attempt)
			}
			for _, attempt := range task.Previous {
				writeContextAttempt(text, "Previous", attempt)
			}
		}
	}
	if r := view.Review; r != nil {
		fmt.Fprintf(text, "Review · revision %d\n", r.Revision)
		if r.Source != nil {
			fmt.Fprintf(text, "Review source %s · %s\n", cli.TerminalText(r.Source.Revision), cli.TerminalText(r.Source.Digest))
		}
		if r.Target > 0 {
			fmt.Fprintf(text, "Target #%d", r.Target)
			if r.RequestID > 0 {
				fmt.Fprintf(text, " · request #%d", r.RequestID)
			}
			fmt.Fprintln(text)
		}
		if r.DecisionID > 0 {
			fmt.Fprintf(text, "Decision #%d · %s · current %t\n", r.DecisionID, r.Decision, r.Current)
		}
		if r.Round != nil {
			writeContextMarker(text, r.Round)
		}
		for _, item := range r.Findings {
			fmt.Fprintf(text, "Finding #%d · %s\n", item.Number, cli.TerminalText(item.Text))
			if item.Marker != nil {
				writeContextMarker(text, item.Marker)
			}
			if item.EventID > 0 {
				fmt.Fprintf(text, "Correction #%d · %s\n", item.EventID, item.Outcome)
			}
		}
		if len(r.Verification) > 0 {
			fmt.Fprintln(text, "Verification events", r.Verification)
		}
	}
	if v := view.Verify; v != nil {
		fmt.Fprintf(text, "Verification · revision %d\n", v.Revision)
		if steps := v.NamedSteps; steps != nil {
			if len(steps.Open) == 0 && view.Omitted["named_steps.open"] == 0 {
				fmt.Fprintln(text, "No open named steps")
			}
			writeNamedSteps(text, "Open", steps.Open)
			writeNamedSteps(text, "Finished", steps.Recent)
		} else {
			fmt.Fprintln(text, "Named steps unavailable")
		}
		writeContextChecks(text, "Session", v.Session)
		writeContextChecks(text, fmt.Sprintf("Task #%d", v.TaskID), v.Task)
	}
	for _, key := range slices.Sorted(maps.Keys(view.Omitted)) {
		fmt.Fprintf(text, "Omitted %s · %d\n", key, view.Omitted[key])
	}
	for _, query := range view.FollowUp {
		fmt.Fprintln(text, "Read", cli.TerminalText(query))
	}
}

func writeNamedSteps(text *strings.Builder, state string, steps []rpc.ContextNamedStep) {
	for _, step := range steps {
		fmt.Fprintf(text, "%s step #%d · %s", state, step.StepID, cli.TerminalText(step.Name))
		if step.TaskID != nil {
			fmt.Fprintf(text, " · task #%d", *step.TaskID)
		}
		if step.Outcome != "" {
			fmt.Fprintf(text, " · %s", step.Outcome)
		}
		fmt.Fprintln(text)
	}
}

func writeContextChecks(text *strings.Builder, scope string, checks []rpc.ContextCheck) {
	for _, check := range checks {
		fmt.Fprintf(text, "%s check #%d · %s · %s", scope, check.Position, cli.TerminalText(check.Name), check.Outcome)
		if check.EventID > 0 {
			fmt.Fprintf(text, " · event #%d", check.EventID)
		}
		fmt.Fprintln(text)
	}
}

func writeContextMarker(text *strings.Builder, m *rpc.ContextMarker) {
	fmt.Fprintf(text, "Review task #%d · %s · %s", m.TaskID, m.Status, cli.TerminalText(m.Summary))
	if m.Superseded {
		fmt.Fprint(text, " · superseded")
	}
	if a := m.Attempt; a != nil {
		fmt.Fprintf(text, " · %s · step %d · %s", a.Actor, a.StepID, a.Outcome)
	}
	fmt.Fprintln(text)
}

func writeContextAttempt(text *strings.Builder, label string, a rpc.ContextAttempt) {
	fmt.Fprintf(text, "%s · step %d · %s · %s\n", label, a.StepID, cli.TerminalText(a.Actor), a.Outcome)
}
