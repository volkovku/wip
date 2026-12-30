package main_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestWorkerHandoff(t *testing.T) {
	continuing, first := runHandoff(t, false)
	fresh, second := runHandoff(t, true)
	if continuing == "" || continuing != fresh {
		t.Fatalf("workflow traces differ or are empty:\n%s\n%s", continuing, fresh)
	}
	const expected = "-Draft\n+Reader\n+Page 1\n+Page 2\n+Page 3\n+Page 4\n+Page 5\n+Index\n"
	if first != expected || second != expected {
		t.Fatalf("fixture diff: %q, %q", first, second)
	}
}

const handoffBase = "reader-start"
const handoffDetails = "Append Page 3.\n"

func handoffPlan() string {
	var plan strings.Builder
	plan.WriteString("# Write a reader\n## Checks\n- Pages\n- Layout\n")
	for i := 1; i <= 7; i++ {
		switch i {
		case 6:
			plan.WriteString("## Task 6 Final testing #1\n### Criterion 1\nBoth checks passed.\n")
		case 7:
			plan.WriteString("## Task 7 Full review #1\n")
		default:
			fmt.Fprintf(&plan, "## Task %d Page %d\nAppend Page %d.\n", i, i, i)
			if i == 3 {
				plan.WriteString(strings.Repeat("Keep the preceding pages in order. ", 700))
				plan.WriteString("\n")
			}
			fmt.Fprintf(&plan, "### Checks\n- Page %d\n", i)
		}
		if i > 1 {
			fmt.Fprintf(&plan, "### Requires\n- %d\n", i-1)
		}
	}
	return plan.String()
}

// A worker gets only the assignment and CLI connection. Its pickup reads the
// stored checkpoint and verifies the file against the snapshot independently.
type handoffWorker struct {
	editorCLI
	root   string
	replay *json.Encoder
}

func (w handoffWorker) file() string {
	return filepath.Join(w.root, "reader.txt")
}

func (w handoffWorker) contents(path string) string {
	w.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		w.t.Fatal(err)
	}
	return string(data)
}

func (w handoffWorker) write(path, data string) {
	w.t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		w.t.Fatal(err)
	}
}

func (w handoffWorker) digest() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(w.contents(w.file()))))
}

func (w handoffWorker) read(result any, args ...string) {
	w.t.Helper()
	raw := w.run(append(args, "--json")...)
	if err := json.Unmarshal([]byte(raw), result); err != nil {
		w.t.Fatal(err)
	}
	if w.replay != nil {
		row := struct {
			Command string          `json:"command"`
			Reply   json.RawMessage `json:"reply"`
			Digest  string          `json:"live_digest"`
		}{strings.Join(args, " "), json.RawMessage(raw), w.digest()}
		if err := w.replay.Encode(row); err != nil {
			w.t.Fatal(err)
		}
	}
}

func (w handoffWorker) checkpoint() rpc.CheckpointResult {
	w.t.Helper()
	var cp rpc.CheckpointResult
	w.read(&cp, "checkpoint-show")
	if cp.SessionID != w.id || cp.Report == nil || cp.Report.BaseCommit != handoffBase || cp.Report.Revision != 1 {
		w.t.Fatal(cp)
	}
	return cp
}

func (w handoffWorker) save(next string, refs ...string) {
	w.t.Helper()
	report := rpc.CheckpointReport{Reporter: "tdd", Revision: 1, BaseCommit: handoffBase,
		Environment: map[string]string{}, NextAction: next, CheckRefs: []string{}}
	if next != "Start page 1" {
		cp := w.checkpoint()
		report = *cp.Report
		report.IfEventID = cp.EventID
		report.NextAction = next
	}
	report.CheckRefs = append(report.CheckRefs, refs...)
	report.VerifiedDigest = w.digest()
	report.VerifiedSnapshot = filepath.Join(filepath.Dir(w.root), report.VerifiedDigest)
	w.write(report.VerifiedSnapshot, w.contents(w.file()))
	if report.InitialSnapshot == "" {
		report.InitialSnapshot = report.VerifiedSnapshot
	}
	data, err := json.Marshal(report)
	if err != nil {
		w.t.Fatal(err)
	}
	w.reviewEvent("checkpoint-set", string(data))
}

func (w handoffWorker) context(view string) rpc.SessionContext {
	w.t.Helper()
	args := []string{"session-context"}
	if view != "" {
		args = append(args, "--view", view)
	}
	var got rpc.SessionContext
	w.read(&got, args...)
	if got.SessionID != w.id || got.ProjectID != "reader" || got.Branch != "demo" || got.WorkingTree != w.root ||
		got.Revision == nil || *got.Revision != 1 || got.Approval == nil || *got.Approval != "approved" || got.State != "open" ||
		got.Checkpoint == nil || got.Checkpoint.Revision != 1 || got.Checkpoint.BaseCommit != handoffBase || got.Checkpoint.Blocker != "" ||
		got.Source == nil || got.Source.Revision != handoffBase || got.Source.Digest != got.Checkpoint.VerifiedDigest ||
		len(got.Truncated) != 0 || got.OmittedClaims != 0 || got.Checks.Required != 2 {
		w.t.Fatalf("%s action %s checkpoint %+v source %+v", view, got.Action, got.Checkpoint, got.Source)
	}
	if view != "" && (got.View == nil || !got.View.Fits()) {
		w.t.Fatal(got.View)
	}
	return got
}

func (w handoffWorker) eligible(got rpc.SessionContext) bool {
	return got.Draft == nil && got.Source.Digest == w.digest() &&
		w.contents(got.Checkpoint.VerifiedSnapshot) == w.contents(w.file())
}

func (w handoffWorker) pickup(view, action string) rpc.SessionContext {
	w.t.Helper()
	got := w.context(view)
	if !w.eligible(got) || got.Action != action || got.Actor != "agent" || len(got.Claims) != 0 || got.View != nil && view != "task" && len(got.View.Omitted) != 0 {
		w.t.Fatal(got)
	}
	return got
}

func (w handoffWorker) contract(id int, action string) rpc.SessionContext {
	w.t.Helper()
	got := w.pickup("task", action)
	contract := got.View.Contract
	if got.TaskID == nil || *got.TaskID != int64(id) || got.Task.TaskID != int64(id) || got.Task.Version <= 0 ||
		got.Task.Status != "open" || got.Task.Claim != nil || got.Task.BlockReason != nil ||
		contract.TaskID != int64(id) || contract.Revision != 1 || len(contract.UnmetPrerequisites) != 0 ||
		!slices.Equal(contract.SessionChecks, []string{"Pages", "Layout"}) {
		w.t.Fatal(got)
	}
	if id == 3 {
		if len(got.View.Omitted) != 1 || got.View.Omitted["details"] != 1 || !slices.Equal(got.View.FollowUp, []string{"wip task-show 3 --session-id " + w.id + " --json"}) {
			w.t.Fatal(got.View)
		}
		var detail rpc.TaskDetail
		w.read(&detail, "task-show", "3")
		if detail.SessionID != w.id || detail.TaskID != 3 || *detail.Revision != 1 || *detail.Approval != "approved" ||
			detail.Version != got.Task.Version || !strings.HasPrefix(detail.Details, handoffDetails) || len(detail.Details) < rpc.ContextViewLimit {
			w.t.Fatal(detail.Version, len(detail.Details))
		}
		contract.Details = detail.Details
	} else if len(got.View.Omitted) != 0 {
		w.t.Fatal(got.View)
	}
	return got
}

func (w handoffWorker) active(id int, actor, step, view string) rpc.SessionContext {
	w.t.Helper()
	got := w.context(view)
	if got.Action != "continue" || got.Actor != actor || got.Draft != nil || got.TaskID == nil || *got.TaskID != int64(id) || got.Task.TaskID != int64(id) ||
		got.Task.Claim == nil || got.Task.Claim.Actor != actor || fmt.Sprint(got.Task.Claim.StepID) != step ||
		got.Task.Status != "active" || len(got.Claims) != 1 || got.Claims[0].TaskID != int64(id) ||
		got.Task.Version <= 0 {
		w.t.Fatal(got)
	}
	return got
}

func (w handoffWorker) claim(got rpc.SessionContext, actor string) string {
	w.t.Helper()
	step := strings.TrimSpace(w.run("task-start", fmt.Sprint(got.Task.TaskID), "--actor", actor, "--if-version", fmt.Sprint(got.Task.Version)))
	active := w.active(int(got.Task.TaskID), actor, step, "")
	if !w.eligible(active) || active.Task.Version <= got.Task.Version {
		w.t.Fatal(active)
	}
	return step
}

func handoffReport(name, outcome, digest string) string {
	return fmt.Sprintf(`{"reporter":"tdd","revision":1,"name":%q,"outcome":%q,"started_at":"2026-01-01T10:00:00Z","finished_at":"2026-01-01T10:00:01Z","source_revision":%q,"source_digest":%q}`, name, outcome, handoffBase, digest)
}

func (w handoffWorker) close(id int, step, actor string) {
	w.t.Helper()
	got := w.active(id, actor, step, "")
	if !w.eligible(got) {
		w.t.Fatal(got)
	}
	w.run("task-done", fmt.Sprint(id), "--actor", actor, "--if-version", fmt.Sprint(got.Task.Version))
}

func (w handoffWorker) pages() {
	w.t.Helper()
	for i := 1; i <= 5; i++ {
		got := w.contract(i, "start")
		name := fmt.Sprintf("Page %d", i)
		if !slices.Equal(got.View.Contract.Checks, []string{name}) || !strings.HasPrefix(got.View.Contract.Details, "Append "+name+".") {
			w.t.Fatal(got.View.Contract)
		}
		step := w.claim(got, "tdd")
		before := w.contents(w.file())
		w.write(w.file(), before+name+"\n")
		check := w.active(i, "tdd", step, "verify")
		if !slices.Equal(check.View.Verify.Task, []rpc.ContextCheck{{Name: name, Position: 1, Outcome: "missing"}}) ||
			w.contents(w.file()) != before+name+"\n" || w.eligible(check) {
			w.t.Fatal(check)
		}
		event := w.reviewEvent("task-check", fmt.Sprint(i), handoffReport(name, "passed", w.digest()), "--if-version", fmt.Sprint(check.Task.Version))
		w.save("Close "+name, fmt.Sprintf("Page check event %d", event))
		w.close(i, step, "tdd")
	}
}

func (w handoffWorker) verifyChecks(got rpc.SessionContext, outcome string, pending int) {
	w.t.Helper()
	checks := got.View.Verify.Session
	if len(got.View.Omitted) != 0 || got.Checks.Pending != pending || len(checks) != 2 || checks[0].Name != "Pages" || checks[1].Name != "Layout" ||
		checks[0].Outcome != "passed" || checks[0].EventID == 0 || checks[1].Outcome != outcome ||
		(checks[1].EventID == 0) != (outcome == "missing") ||
		(pending == 0) != (got.Checks.First == nil) || pending != 0 && got.Checks.First.Name != "Layout" {
		w.t.Fatal(got)
	}
}

func (w handoffWorker) testing() {
	w.t.Helper()
	w.run("plan-draft")
	draft := w.context("task")
	if draft.Draft == nil || w.eligible(draft) {
		w.t.Fatal(draft)
	}
	w.run("plan-discard", "--revision", "2")
	before := w.contents(w.file())
	w.write(w.file(), before+"unfinished\n")
	stale := w.context("task")
	if w.eligible(stale) {
		w.t.Fatal("stale source accepted")
	}
	w.write(w.file(), before)
	got := w.contract(6, "start")
	if got.Checks.Pending != 2 || got.Task.Summary != "Final testing #1" || len(got.View.Contract.Criteria) != 1 {
		w.t.Fatal(got)
	}
	step := w.claim(got, "tdd")
	w.reject("", "task-start", "6", "--actor", "other")
	w.reject("", "task-start", "6", "--actor", "tdd")
	w.reviewEvent("session-verify", handoffReport("Pages", "passed", w.digest()))
	// Recover the recorded result from the live view as if its reply was lost.
	recorded := w.active(6, "tdd", step, "verify")
	w.verifyChecks(recorded, "missing", 1)
	w.save("Resume Layout", fmt.Sprintf("Pages event %d, step %s", recorded.View.Verify.Session[0].EventID, step))
	active := w.active(6, "tdd", step, "")
	w.run("task-handoff", "6", `{"reporter":"tdd","done":["Pages"],"remaining":["Layout"],"decisions":[],"uncertainties":[]}`, "--if-version", fmt.Sprint(active.Task.Version))
	w.active(6, "tdd", step, "")
	w.run("step-finish", step, "--outcome", "interrupted")
}

func (w handoffWorker) resumeTesting() {
	w.t.Helper()
	got := w.contract(6, "resume")
	cp := w.checkpoint()
	handoff := got.View.Contract.Handoff
	if cp.EventID != got.Checkpoint.EventID || cp.Report.NextAction != "Resume Layout" || handoff == nil ||
		!slices.Equal(handoff.Done, []string{"Pages"}) || !slices.Equal(handoff.Remaining, []string{"Layout"}) {
		w.t.Fatal(cp, handoff)
	}
	step := w.claim(got, "tdd")
	checks := w.active(6, "tdd", step, "verify")
	w.verifyChecks(checks, "missing", 1)
	w.reviewEvent("session-verify", handoffReport("Layout", "failed", w.digest()))
	failed := w.active(6, "tdd", step, "verify")
	w.verifyChecks(failed, "failed", 1)
	w.reject("", "task-done", "6", "--actor", "tdd")
	w.reviewEvent("session-verify", handoffReport("Layout", "passed", w.digest()))
	ready := w.active(6, "tdd", step, "verify")
	w.verifyChecks(ready, "passed", 0)
	criterion := strings.Replace(handoffReport("Both checks passed.", "passed", w.digest()), "{", `{"criterion_id":1,`, 1)
	w.reviewEvent("task-check", "6", criterion, "--if-version", fmt.Sprint(ready.Task.Version))
	w.save("Review", fmt.Sprintf("Pages %d, Layout %d", ready.View.Verify.Session[0].EventID, ready.View.Verify.Session[1].EventID))
	w.close(6, step, "tdd")
}

func (w handoffWorker) review() {
	w.t.Helper()
	got := w.contract(7, "start")
	if got.Task.Summary != "Full review #1" || got.Checks.Pending != 0 {
		w.t.Fatal(got)
	}
	step := w.claim(got, "review")
	w.close(7, step, "review")
	ready := w.pickup("review", "review")
	if ready.Checks.Pending != 0 || len(ready.View.Review.Verification) != 2 {
		w.t.Fatal(ready)
	}
	decision := w.reviewEvent("session-review", fmt.Sprintf(`{"reporter":"review","revision":1,"decision":"changes_requested","findings":["Replace draft title","Append index"],"source_revision":%q,"source_digest":%q}`, handoffBase, w.digest()))
	w.run("correction-add", fmt.Sprintf(`{"reporter":"lead","revision":1,"review_id":%d,"corrections":[{"finding":2,"location":"reader.txt","trigger":"Index missing","check":"Index"},{"finding":1,"location":"reader.txt","trigger":"Draft title","check":"Title"}]}`, decision))
	for i, name := range []string{"Index", "Title"} {
		w.run("task-add", "--review-task", "--summary", name, "--review-id", fmt.Sprint(decision), "--finding", fmt.Sprint(2-i))
	}
}

func (w handoffWorker) correction(finding int64) {
	w.t.Helper()
	got := w.pickup("review", "correct")
	review := got.View.Review
	if review.DecisionID <= 0 || review.Decision != "changes_requested" || len(review.Findings) != 2 || len(got.View.Omitted) != 0 ||
		review.Findings[0].Number != 2 || review.Findings[1].Number != 1 ||
		got.ReviewTaskID != got.Task.TaskID || got.Task.ReviewID != review.DecisionID || got.Task.Finding != finding ||
		!got.Task.ReviewTask || got.Task.ReviewSuperseded || got.Task.Status != "open" || got.Task.Claim != nil {
		w.t.Fatal(got)
	}
	item := review.Findings[2-finding]
	if item.Marker.TaskID != got.ReviewTaskID || item.Marker.Status != "open" || item.Marker.Attempt != nil {
		w.t.Fatal(item)
	}
	if finding == 1 {
		previous := review.Findings[0]
		if previous.Outcome != "passed" || previous.EventID == 0 || previous.Marker.Status != "closed" ||
			previous.Marker.Attempt == nil || previous.Marker.Attempt.Actor != "tdd" || previous.Marker.Attempt.Outcome != "succeeded" {
			w.t.Fatal(previous)
		}
	}
	cp := w.checkpoint()
	if cp.EventID != got.Checkpoint.EventID || cp.Report.VerifiedDigest != w.digest() || cp.LatestReview == nil ||
		cp.LatestReview.Decision != "changes_requested" || *cp.LatestReview.SourceDigest != review.Source.Digest || review.Source.Revision != handoffBase {
		w.t.Fatal(cp)
	}
	if finding == 1 && (cp.Report.NextAction != "Completed finding 2" || !slices.Contains(cp.Report.CheckRefs, fmt.Sprintf("Decision %d finding 2 event %d step %d", review.DecisionID, review.Findings[0].EventID, review.Findings[0].Marker.Attempt.StepID))) {
		w.t.Fatal(cp)
	}
	step := strings.TrimSpace(w.run("step-start", item.Marker.Summary, "--review-task", fmt.Sprint(got.ReviewTaskID), "--actor", "tdd"))
	active := w.context("")
	if active.Action != "correct" || active.ReviewTaskID != got.ReviewTaskID || active.Task.ReviewAttempt == nil ||
		active.Task.ReviewAttempt.Actor != "tdd" || fmt.Sprint(active.Task.ReviewAttempt.StepID) != step || !w.eligible(active) {
		w.t.Fatal(active)
	}
	before := w.contents(w.file())
	if finding == 2 {
		w.write(w.file(), before+"Index\n")
	} else {
		w.write(w.file(), strings.Replace(before, "Draft\n", "Reader\n", 1))
	}
	report := strings.Replace(handoffReport(item.Marker.Summary, "passed", w.digest()), "{", fmt.Sprintf(`{"review_id":%d,"finding":%d,`, review.DecisionID, finding), 1)
	event := w.reviewEvent("correction-check", report)
	w.save(fmt.Sprintf("Completed finding %d", finding), fmt.Sprintf("Decision %d finding %d event %d step %s", review.DecisionID, finding, event, step))
}

func (w handoffWorker) repeat() {
	w.t.Helper()
	got := w.pickup("verify", "verify")
	if got.Checks.Pending != 2 || got.View.Verify.Session[0].Outcome != "missing" || got.View.Verify.Session[1].Outcome != "missing" {
		w.t.Fatal(got)
	}
	w.reject("checks", "session-review", fmt.Sprintf(`{"reporter":"review","revision":1,"decision":"approved","findings":[],"source_revision":%q,"source_digest":%q}`, handoffBase, w.digest()))
	step := strings.TrimSpace(w.run("step-start", "Final testing #2"))
	for _, name := range []string{"Pages", "Layout"} {
		w.reviewEvent("session-verify", handoffReport(name, "passed", w.digest()))
	}
	ready := w.pickup("verify", "review")
	w.verifyChecks(ready, "passed", 0)
	w.run("step-finish", step, "--outcome", "succeeded")
	w.run("task-add", "--review-task", "--summary", "Full review #2")
	round := w.pickup("review", "review")
	if round.View.Review.Round == nil || round.View.Review.Round.TaskID != round.ReviewTaskID || len(round.View.Review.Verification) != 2 {
		w.t.Fatal(round)
	}
	marker := strings.TrimSpace(w.run("step-start", "Full review #2", "--review-task", fmt.Sprint(round.ReviewTaskID), "--actor", "review"))
	active := w.pickup("", "review")
	if active.Task.ReviewAttempt == nil || active.Task.ReviewAttempt.Actor != "review" || fmt.Sprint(active.Task.ReviewAttempt.StepID) != marker {
		w.t.Fatal(active)
	}
	destination := filepath.Join(filepath.Dir(w.root), "destination")
	w.reviewEvent("session-review", fmt.Sprintf(`{"reporter":"review","revision":1,"decision":"approved","findings":[],"source_revision":%q,"source_digest":%q}`, handoffBase, w.digest()), "--delivery", destination)
}

func (w handoffWorker) delivery(testing bool) {
	w.t.Helper()
	got := w.pickup("delivery", "step-start")
	delivery := got.View.Delivery
	item, actor := delivery.Apply, "lead"
	if testing {
		if delivery.Apply.Status != "closed" || delivery.Apply.Attempt == nil || delivery.Apply.Attempt.Outcome != "succeeded" {
			w.t.Fatal(delivery)
		}
		item, actor = delivery.Testing, "tdd"
	}
	if got.DeliveryTask.TaskID != item.TaskID || got.DeliveryTask.Delivery.ReviewID != delivery.ReviewID || delivery.ReviewID <= 0 ||
		delivery.Destination != filepath.Join(filepath.Dir(w.root), "destination") || got.Checks.Pending != 0 || item.Status != "open" {
		w.t.Fatal(got)
	}
	step := strings.TrimSpace(w.run("step-start", item.Summary, "--delivery-task", fmt.Sprint(item.TaskID), "--actor", actor))
	active := w.context("")
	if active.Action != "step-finish" || active.Actor != actor || active.DeliveryTask.TaskID != item.TaskID ||
		active.DeliveryTask.Delivery.Actor != actor || fmt.Sprint(active.DeliveryTask.Delivery.StepID) != step || !w.eligible(active) {
		w.t.Fatal(active)
	}
	if !testing {
		w.write(delivery.Destination, w.contents(w.file()))
	}
	if w.contents(delivery.Destination) != w.contents(got.Checkpoint.VerifiedSnapshot) {
		w.t.Fatal("destination differs from reviewed source")
	}
	w.run("step-finish", step, "--outcome", "succeeded")
}

func (w handoffWorker) trace() string {
	w.t.Helper()
	var history rpc.History
	w.read(&history, "session-history")
	var claims []int64
	var decisions []string
	var interrupted, finished int
	var owner int64
	var digest string
	var pending string
	var seenSteps = map[int64]bool{}
	var checks, corrections []string
	open := map[int64]bool{}
	for i := range history.Events {
		event := &history.Events[i]
		event.Time = ""
		switch event.Kind {
		case "task-started":
			if owner != 0 {
				w.t.Fatal("overlapping claims", event)
			}
			owner = *event.TaskID
			claims = append(claims, owner)
		case "task-completed":
			if *event.TaskID != owner {
				w.t.Fatal("wrong owner", event)
			}
			owner = 0
		case "checkpoint-set":
			digest = event.Checkpoint.VerifiedDigest
			if pending != "" && pending != digest {
				w.t.Fatal("checkpoint did not bind reported source", event)
			}
			pending = ""
		case "session-review":
			if *event.Review.SourceDigest != digest || *event.Review.SourceRevision != handoffBase {
				w.t.Fatal(event)
			}
			decisions = append(decisions, event.Review.Decision)
		case "step-started":
			if seenSteps[*event.StepID] {
				w.t.Fatal("duplicate start", event)
			}
			seenSteps[*event.StepID] = true
			open[*event.StepID] = true
		case "step-finished":
			if !open[*event.StepID] {
				w.t.Fatal("duplicate result", event)
			}
			delete(open, *event.StepID)
			finished++
			if event.Outcome == "interrupted" {
				interrupted++
				if owner != 6 || *event.TaskID != owner {
					w.t.Fatal(event)
				}
				owner = 0
			} else if event.Outcome != "succeeded" {
				w.t.Fatal(event)
			}
		}
		if report := event.CheckReport; report != nil {
			if *report.SourceRevision != handoffBase {
				w.t.Fatal(report)
			}
			if event.Kind == "task-check" && *event.TaskID < 6 {
				pending = *report.SourceDigest
			} else if *report.SourceDigest != digest {
				w.t.Fatal(report)
			}
			checks = append(checks, report.Name+" "+report.Outcome)
		}
		if fix := event.CorrectionCheck; fix != nil {
			if *fix.SourceRevision != handoffBase {
				w.t.Fatal(fix)
			}
			pending = *fix.SourceDigest
			corrections = append(corrections, fmt.Sprintf("%d %s", fix.Finding, fix.Outcome))
		}
	}
	if owner != 0 || pending != "" || digest != w.digest() || !slices.Equal(decisions, []string{"changes_requested", "approved"}) ||
		finished != 14 || interrupted != 1 ||
		!slices.Equal(claims, []int64{1, 2, 3, 4, 5, 6, 6, 7}) || len(open) != 0 ||
		!slices.Equal(checks, []string{"Page 1 passed", "Page 2 passed", "Page 3 passed", "Page 4 passed", "Page 5 passed", "Pages passed", "Layout failed", "Layout passed", "Both checks passed. passed", "Pages passed", "Layout passed"}) ||
		!slices.Equal(corrections, []string{"2 passed", "1 passed"}) {
		w.t.Fatal(claims, open, checks, corrections)
	}
	data, err := json.Marshal(history.Events)
	if err != nil {
		w.t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), filepath.Dir(w.root), "/fixture")
}

func runHandoff(t *testing.T, fresh bool) (trace, diff string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "reader")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	cmd, _ := sessionServer(t)
	defer output(t, cmd("server-stop"))
	id := strings.TrimSpace(output(t, cmd("session-start", "--project-id", "reader", "--issue", "Write a reader", "--branch", "demo", "--working-tree", root)))
	c := editorCLI{t, cmd, id}
	c.stream("plan-import", handoffPlan())
	c.run("plan-approve", "--revision", "1")
	worker := func(phase string) handoffWorker {
		if fresh && phase == "B" {
			output(t, cmd("server-stop"))
			output(t, cmd("server-start"))
		}
		w := handoffWorker{editorCLI: c, root: root}
		if dir := os.Getenv("WIP_HANDOFF_REPLAY_DIR"); !fresh && dir != "" {
			file, err := os.OpenFile(filepath.Join(dir, phase+".jsonl"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := file.Close(); err != nil {
					t.Error(err)
				}
			})
			w.replay = json.NewEncoder(file)
		}
		return w
	}
	w := worker("A")
	w.write(w.file(), "Draft\n")
	w.save("Start page 1")
	w.pages()
	w.save("Start final testing")
	if fresh {
		w = worker("B")
	} else {
		w.replay = worker("B").replay
	}
	cp := w.checkpoint()
	if cp.Report.NextAction != "Start final testing" || cp.Report.VerifiedDigest != w.digest() {
		t.Fatal(cp)
	}
	w.testing()
	if fresh {
		w = worker("B")
	}
	w.resumeTesting()
	w.review()
	w.correction(2)
	if fresh {
		w = worker("B")
	}
	w.correction(1)
	w.repeat()
	w.delivery(false)
	if fresh {
		w = worker("B")
	}
	w.delivery(true)
	w.pickup("", "session-finish")
	w.run("session-finish")
	cp = w.checkpoint()
	destination := filepath.Join(filepath.Dir(root), "destination")
	if w.contents(destination) != w.contents(w.file()) || w.contents(destination) != w.contents(cp.Report.VerifiedSnapshot) {
		t.Fatal("wrong final destination")
	}
	diff = "-" + w.contents(cp.Report.InitialSnapshot) + "+" + strings.ReplaceAll(strings.TrimSuffix(w.contents(destination), "\n"), "\n", "\n+") + "\n"
	return w.trace(), diff
}
