package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/bootstrap"
)

func sessionExport(ctx context.Context, op cli.Operation) error {
	report, err := bootstrap.ExportSession(ctx, op.SessionID)
	if err != nil {
		return err
	}
	if op.JSON {
		return json.NewEncoder(os.Stdout).Encode(report)
	}
	_, err = os.Stdout.WriteString(sessionMarkdown(report))
	return err
}

func sessionMarkdown(report rpc.SessionExport) string {
	var text strings.Builder
	text.WriteString("# Session export\n\nAgent reports\n\n")
	// Indent each line independently to keep supplied markup and references inert.
	line := func(format string, values ...any) {
		formatted := strings.ReplaceAll(fmt.Sprintf(format, values...), "\r\n", "\n")
		for raw := range strings.SplitSeq(formatted, "\n") {
			fmt.Fprintln(&text, "   ", cli.TerminalText(raw))
		}
	}
	line("Project %s", report.ProjectID)
	line("Session %s", report.SessionID)
	line("Branch %s", report.Branch)
	line("Worktree %s", report.WorkingTree)
	line("State %s", report.State)
	line("Progress %d/%d", report.Next.Completed, report.Next.Total)
	if report.Work != nil {
		line("Work %s", workAt(report.Work, time.Time{}))
	}
	if report.Next.DeliveryTask == nil {
		line("Next %s (%s) %s", report.Next.Action, report.Next.Actor, report.Next.Reason)
	}
	if draft := report.Next.Draft; draft != nil {
		line("Draft %d %s %s", draft.Revision, draft.Approval, draft.Reason)
	}
	text.WriteString("\n## Plan\n\n")
	if report.Plan == nil {
		line("No plan")
	} else {
		line("Revision %d %s", report.Plan.Revision, report.Plan.Approval)
		line("%s", report.Plan.Markdown)
		text.WriteString("\n## Tasks\n\n")
		for _, task := range report.Tasks {
			line("#%d %s %s", task.TaskID, task.Status, taskLabel(task.TaskSummary, time.Time{}))
			if task.Work != nil && task.Delivery == nil && !task.ReviewTask && task.Testing == nil {
				line("Work %s", workAt(task.Work, time.Time{}))
			}
			if a := task.ReviewAttempt; a != nil {
				line("Step %d · started %s", a.StepID, a.StartedAt)
				if a.FinishedAt != "" {
					line("Finished %s", a.FinishedAt)
				}
			}
			if d := task.Delivery; d != nil {
				line("Destination %s", d.Destination)
				if d.StepID != 0 {
					line("Step %d · started %s", d.StepID, d.StartedAt)
					if d.FinishedAt != "" {
						line("Finished %s", d.FinishedAt)
					}
				}
			}
			if r := task.Testing; r != nil {
				line("Source %s · %s", r.Revision, r.Digest)
				for _, attempt := range task.TestingAttempts {
					outcome := attempt.Outcome
					if outcome == "" {
						outcome = "active"
					}
					line("Step %d · %s · %s · started %s", attempt.StepID, outcome, attempt.Actor, attempt.StartedAt)
					if attempt.FinishedAt != "" {
						line("Finished %s", attempt.FinishedAt)
					}
				}
			}
			if task.Claim != nil {
				line("Claimed by %s (step %d)", task.Claim.Actor, task.Claim.StepID)
			}
			if task.BlockReason != nil {
				line("Blocked %s", *task.BlockReason)
			}
			if len(task.UnmetPrerequisites) > 0 {
				line("Waiting for tasks %v", task.UnmetPrerequisites)
			}
			if h := task.Handoff; h != nil {
				line("Handoff from %s", h.Reporter)
				for _, section := range []struct {
					label string
					items []string
				}{{"Done", h.Done}, {"Remaining", h.Remaining}, {"Decision", h.Decisions}, {"Uncertainty", h.Uncertainties}} {
					for _, item := range section.items {
						line("%s %s", section.label, item)
					}
				}
			}
		}
	}
	if report.Next.DeliveryTask != nil {
		line("Next %s (%s) %s", report.Next.Action, report.Next.Actor, report.Next.Reason)
	}
	if len(report.Decisions) > 0 {
		text.WriteString("\n## Decisions\n\n")
		for _, decision := range report.Decisions {
			scope := "Session"
			if decision.TaskID != nil {
				scope = fmt.Sprintf("Task #%d", *decision.TaskID)
			}
			line("Event %d · %s · %s · %s", decision.EventID, scope, decision.Actor, decision.Text)
			if decision.Reason != "" {
				line("Reason %s", decision.Reason)
			}
		}
	}
	text.WriteString("\n## Checkpoint\n\n")
	if report.Checkpoint == nil {
		line("No checkpoint")
	} else {
		cp := report.Checkpoint
		saved := cp.Report
		label := "Revision"
		if cp.EarlierRevision {
			label = "Earlier revision"
		}
		line("%s %d · event %d · %s", label, saved.Revision, cp.EventID, saved.Reporter)
		line("Base commit %s", saved.BaseCommit)
		line("Initial snapshot %s", saved.InitialSnapshot)
		if saved.VerifiedSnapshot != "" {
			line("Verified snapshot %s · digest %s", saved.VerifiedSnapshot, saved.VerifiedDigest)
		}
		if saved.TaskID != 0 {
			line("Unfinished task #%d · starting snapshot %s", saved.TaskID, saved.TaskSnapshot)
		}
		for _, ref := range saved.CheckRefs {
			line("Check reference %s", ref)
		}
		for _, key := range slices.Sorted(maps.Keys(saved.Environment)) {
			line("Environment %s=%s", key, saved.Environment[key])
		}
		if saved.Blocker != "" {
			line("Blocker %s", saved.Blocker)
		}
		if saved.NextAction != "" {
			line("Checkpoint next action %s", saved.NextAction)
		}
	}
	if len(report.ActiveCorrections) > 0 {
		text.WriteString("\n## Active corrections\n\n")
	}
	for _, fix := range report.ActiveCorrections {
		label := "Pending correction"
		if fix.Latest != nil && fix.Latest.Outcome == "passed" {
			label = "Passed correction"
		}
		line("%s · review %d · finding %d · %s", label, fix.ReviewID, fix.Finding, fix.Text)
	}
	if len(report.Evidence) > 0 {
		text.WriteString("\n## Checks and reviews\n\n")
		if source := report.CurrentSource; source != nil {
			line("Current source %s · digest %s", source.Revision, source.Digest)
		}
		for _, item := range report.Evidence {
			writeEvidence(line, item)
		}
	}
	return text.String()
}

func writeEvidence(line func(string, ...any), item rpc.ExportEvidence) {
	label := "Earlier"
	if item.Current {
		label = "Current"
	}
	scope := "Session"
	if item.TaskID != nil {
		scope = fmt.Sprintf("Task #%d", *item.TaskID)
	}
	line("%s · revision %d · event %d · %s", label, item.Revision, item.EventID, scope)
	switch {
	case item.Check != nil:
		writeExportCheck(line, item.Check)
	case item.Review != nil:
		review := item.Review
		line("Final review · %s · %s", review.Reporter, review.Decision)
		writeSource(line, review.SourceRevision, review.SourceDigest)
		for i, finding := range review.Findings {
			line("Finding %d · %s", i+1, finding)
		}
	case item.TaskReview != nil:
		review := item.TaskReview
		if review.RequestID == 0 {
			line("Early review request · %s · %s", review.Reporter, review.Risk)
		} else {
			line("Early review · request %d · %s · %s", review.RequestID, review.Reporter, review.Decision)
			for i, finding := range *review.Findings {
				line("Finding %d · %s", i+1, finding)
			}
		}
		writeSource(line, &review.SourceRevision, &review.SourceDigest)
	case item.Correction != nil:
		batch := item.Correction
		line("Corrections · review %d · %s", batch.ReviewID, batch.Reporter)
		for _, fix := range batch.Corrections {
			line("Finding %d · location %s · trigger %s · check %s", fix.Finding, fix.Location, fix.Trigger, fix.Check)
		}
	case item.CorrectionCheck != nil:
		check := item.CorrectionCheck
		line("Correction · review %d · finding %d", check.ReviewID, check.Finding)
		writeExportCheck(line, &check.CheckReport)
	}
}

func writeExportCheck(line func(string, ...any), check *rpc.CheckReport) {
	if check.TestingStepID != 0 {
		line("Testing step #%d", check.TestingStepID)
	}
	line("Check %s · %s · %s · %s to %s", check.Name, check.Outcome, check.Reporter, check.StartedAt, check.FinishedAt)
	if check.CriterionID != 0 {
		line("Criterion %d", check.CriterionID)
	}
	writeSource(line, check.SourceRevision, check.SourceDigest)
	if check.Command != nil {
		line("Command %s", *check.Command)
	}
	if check.Notes != nil {
		line("Notes %s", *check.Notes)
	}
	if check.Evidence != nil {
		for _, ref := range *check.Evidence {
			line("Evidence %s", ref)
		}
	}
}

func writeSource(line func(string, ...any), revision, digest *string) {
	if revision != nil {
		line("Source revision %s", *revision)
	}
	if digest != nil {
		line("Source digest %s", *digest)
	}
}
