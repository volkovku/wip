package main_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/renderer/html"
)

func (c editorCLI) exportSession() rpc.SessionExport {
	c.t.Helper()
	var report rpc.SessionExport
	if err := json.Unmarshal([]byte(c.run("session-export", "--json")), &report); err != nil {
		c.t.Fatal(err)
	}
	return report
}

func TestSessionExportPlan(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "")
	defer output(t, c.cmd("server-stop"))
	empty := c.exportSession()
	if empty.ProjectID != "editor" || empty.SessionID != c.id || empty.Branch != "demo" || empty.WorkingTree != "/missing" || empty.State != "open" || empty.Plan != nil || empty.Checkpoint != nil || empty.Tasks == nil || len(empty.Tasks) != 0 || empty.Next.Action != "import" {
		t.Fatal(empty)
	}
	text := c.run("session-export")
	for _, want := range []string{"# Session export", "Agent reports", c.id, "No plan", "No checkpoint", "Import a plan"} {
		if !strings.Contains(text, want) {
			t.Fatal(text)
		}
	}
	c.run("task-add", "--summary", "First")
	c.run("task-add", "--summary", "Second")
	c.run("task-move", "2", "--position", "1")
	c.run("plan-approve", "--revision", "3")
	c.run("task-done", "2")
	c.run("task-block", "1", "--reason", "Wait for input")
	c.run("decision-add", "Keep stable IDs", "--task-id", "1", "--reason", "Resume later")
	c.run("task-handoff", "1", `{"reporter":"Ada","done":["Old note"],"remaining":[],"decisions":[],"uncertainties":[]}`)
	c.run("task-handoff", "1", `{"reporter":"Ada","done":["Start"],"remaining":["Check links"],"decisions":["Keep IDs"],"uncertainties":["Which input?"]}`)
	active := c.run("plan-export")
	c.run("plan-draft")
	c.run("task-edit", "2", "--summary", "Proposed")
	if draft := c.exportSession().Next.Draft; draft == nil || draft.Approval != "pending" || draft.Revision != 5 {
		t.Fatal(draft)
	}
	c.run("plan-reject", "--revision", "5", "--reason", "Clarify scope")
	report := c.exportSession()
	if report.Plan == nil || report.Plan.Markdown != active || report.Plan.Revision != 3 || report.Plan.Approval != "approved" || len(report.Tasks) != 2 || report.Tasks[0].TaskID != 2 || report.Tasks[0].Status != "closed" || report.Tasks[1].TaskID != 1 || report.Tasks[1].Status != "blocked" || len(report.Decisions) != 1 || report.Decisions[0].Reason != "Resume later" {
		t.Fatal(report)
	}
	var next rpc.SessionNext
	var detail rpc.TaskDetail
	if err := json.Unmarshal([]byte(c.run("session-next", "--json")), &next); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(c.run("task-show", "1", "--json")), &detail); err != nil {
		t.Fatal(err)
	}
	task := report.Tasks[1]
	if !reflect.DeepEqual(next, report.Next) || !reflect.DeepEqual(detail.Handoff, task.Handoff) || !reflect.DeepEqual(detail.BlockReason, task.BlockReason) {
		t.Fatal(report)
	}
	text = c.run("session-export")
	for _, want := range []string{"Revision 3 approved", "Draft 5 rejected", "Clarify scope", "Wait for input", "Keep stable IDs", "Resume later", "Check links", "Which input?"} {
		if !strings.Contains(text, want) {
			t.Fatal(text)
		}
	}
	if strings.Contains(text, "Old note") || strings.Contains(text, "Proposed") || strings.Index(text, "#2 closed") >= strings.Index(text, "#1 blocked") {
		t.Fatal(text)
	}
}

func TestSessionExportPaused(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Task 1 First\n## Task 2 Second")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("task-handoff", "2", `{"reporter":"Ada","done":[],"remaining":["Continue"],"decisions":[],"uncertainties":[]}`)
	c.run("checkpoint-set", `{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","verified_snapshot":"/missing/passing","verified_digest":"A","task_id":2,"task_snapshot":"https://example.invalid/before","check_refs":["go test ./..."],"environment":{"TMPDIR":"/var/tmp"},"blocker":"Interrupted"}`)
	c.run("task-edit", "2", "--summary", "Updated")
	c.run("plan-approve", "--revision", "2")
	c.run("session-pause", "--reason", "Waiting")
	report := c.exportSession()
	var checkpoint rpc.CheckpointResult
	if err := json.Unmarshal([]byte(c.run("checkpoint-show", "--json")), &checkpoint); err != nil {
		t.Fatal(err)
	}
	if report.State != "paused" || report.Next.Action != "session-resume" || report.Tasks[1].Handoff == nil || report.Checkpoint == nil || !report.Checkpoint.EarlierRevision || report.Checkpoint.EventID != checkpoint.EventID || !reflect.DeepEqual(report.Checkpoint.Report, checkpoint.Report) {
		t.Fatal(report)
	}
	text := c.run("session-export")
	for _, want := range []string{"Earlier revision 1", "/missing/start", "/missing/passing", "https://example.invalid/before", "Interrupted", "Waiting", "Continue", "go test ./..."} {
		if !strings.Contains(text, want) {
			t.Fatal(text)
		}
	}
}

func TestSessionExportEvidence(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Keep links\n## Checks\n- Build\n## Task 1 Link handling")
	defer output(t, c.cmd("server-stop"))
	const pass = `{"reporter":"Ada","revision":1,"name":"Build","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:09Z","source_revision":"base","source_digest":"%s"}`
	c.run("plan-approve", "--revision", "1")
	first := c.saveSnapshot(0, "A")
	taskCheck := c.reviewEvent("task-check", "1", earlyPass)
	c.run("task-done", "1")
	request := c.reviewEvent("task-review", "1", earlyRequest)
	early := c.reviewEvent("task-review", "1", reviewReply(request, "A", "approved", "[]"))
	suiteA := c.reviewEvent("session-verify", fmt.Sprintf(pass, "A"))
	review := c.reviewEvent("session-review", `{"reporter":"Ben","revision":1,"decision":"changes_requested","findings":["Clear a hidden link"],"source_revision":"base","source_digest":"A"}`)
	batch := c.reviewEvent("correction-add", fmt.Sprintf(`{"reporter":"Ben","revision":1,"review_id":%d,"corrections":[{"finding":1,"location":"reader.go","trigger":"hidden link","check":"Resize"}]}`, review))
	c.saveSnapshot(first, "B")
	stale := c.reviewEvent("session-verify", fmt.Sprintf(pass, "B"))
	fix := c.reviewEvent("correction-check", fmt.Sprintf(`{"reporter":"Ada","revision":1,"review_id":%d,"finding":1,"name":"Resize","outcome":"passed","started_at":"2026-12-27T09:10:00Z","finished_at":"2026-12-27T09:10:01Z","source_revision":"base","source_digest":"B"}`, review))
	c.expectNext("verify")
	suiteB := c.reviewEvent("session-verify", fmt.Sprintf(pass, "B"))
	approval := c.reviewEvent("session-review", `{"reporter":"Ben","revision":1,"decision":"approved","findings":[],"source_revision":"base","source_digest":"B"}`)
	c.run("session-finish")
	report := c.exportSession()
	if !report.AgentReports || report.State != "finished" || report.CurrentSource == nil || report.CurrentSource.Digest != "B" || report.Checkpoint == nil || report.Checkpoint.EarlierRevision || report.Checkpoint.Report.VerifiedDigest != "B" {
		t.Fatal(report)
	}
	var history rpc.History
	if err := json.Unmarshal([]byte(c.run("session-history", "--json")), &history); err != nil {
		t.Fatal(err)
	}
	expected := map[int64]bool{taskCheck: true, request: false, early: false, suiteA: false, review: false, batch: false, stale: false, fix: false, suiteB: true, approval: true}
	if len(report.Evidence) != len(expected) {
		t.Fatal(report.Evidence)
	}
	for _, item := range report.Evidence {
		event := history.Events[0]
		for _, e := range history.Events {
			if e.ID == item.EventID {
				event = e
				break
			}
		}
		if current, ok := expected[item.EventID]; !ok || current != item.Current || event.ID != item.EventID || !reflect.DeepEqual(item.Check, event.CheckReport) || !reflect.DeepEqual(item.TaskReview, event.TaskReview) || !reflect.DeepEqual(item.Review, event.Review) || !reflect.DeepEqual(item.Correction, event.CorrectionBatch) || !reflect.DeepEqual(item.CorrectionCheck, event.CorrectionCheck) {
			t.Fatal(item)
		}
		delete(expected, item.EventID)
	}
	text := c.run("session-export")
	for _, want := range []string{"Earlier", "Current", "Clear a hidden link", "reader.go", "Resize", "approved", "changes_requested", "/missing/B", "base", "Build"} {
		if !strings.Contains(text, want) {
			t.Fatal(text)
		}
	}
	jsonText := c.run("session-export", "--json")
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	if c.run("session-export") != text || c.run("session-export", "--json") != jsonText {
		t.Fatal("export changed after restart")
	}
}

func TestSessionExportBoundary(t *testing.T) {
	t.Parallel()
	var requests atomic.Int64
	trap := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer trap.Close()
	c := newEditor(t, "# Goal\n## Task 1 First\n<img src=\""+trap.URL+"\">\n![link]("+trap.URL+")")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	review := c.reviewEvent("session-review", `{"reporter":"Ben","revision":1,"decision":"changes_requested","findings":["Clear a hidden link"],"source_revision":"base","source_digest":"A"}`)
	c.run("correction-add", fmt.Sprintf(`{"reporter":"Ben","revision":1,"review_id":%d,"corrections":[{"finding":1,"location":"reader.go","trigger":"hidden link","check":"Resize"}]}`, review))
	c.run("session-pause", "--reason", "Wait")
	report := c.exportSession()
	if len(report.ActiveCorrections) != 1 || report.ActiveCorrections[0].ReviewID != review || report.ActiveCorrections[0].Latest != nil {
		t.Fatal(report)
	}
	text := c.run("session-export")
	var rendered bytes.Buffer
	if err := goldmark.New(goldmark.WithRendererOptions(html.WithUnsafe())).Convert([]byte(text), &rendered); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"<img", "<a ", "<script", "invocation_id", "<iframe"} {
		if strings.Contains(rendered.String(), bad) {
			t.Fatal(rendered.String())
		}
	}
	if !strings.Contains(rendered.String(), trap.URL) || requests.Load() != 0 || !strings.Contains(text, "Pending correction") {
		t.Fatal(text)
	}
	if got := c.run("session-history", "--commands", "--json"); !strings.Contains(got, `"command":"session-export"`) {
		t.Fatal(got)
	}
}

func TestSessionExportConcurrentApproval(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Task 1 Original")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("criterion-add", "1", "Visible")
	before := c.run("session-export", "--json")
	approve := c.cmd("plan-approve", "--revision", "2", "--session-id", c.id)
	if err := approve.Start(); err != nil {
		t.Fatal(err)
	}
	during := c.run("session-export", "--json")
	if err := approve.Wait(); err != nil {
		t.Fatal(err)
	}
	after := c.run("session-export", "--json")
	if before == after || (during != before && during != after) || !strings.Contains(before, `"status":"closed"`) || !strings.Contains(after, `"status":"open"`) {
		t.Fatal(before, during, after)
	}
}

func TestSessionExportSize(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Task 1 First\n"+strings.Repeat("&", 760000)+"\n## Task 2 Second")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	handoff := c.cmd("task-handoff", "2", "-", "--session-id", c.id)
	handoff.Stdin = strings.NewReader(`{"reporter":"Ada","done":["` + strings.Repeat("&", 700000) + `"],"remaining":[],"decisions":[],"uncertainties":[]}`)
	output(t, handoff)
	for _, args := range [][]string{{"session-export"}, {"session-export", "--json"}} {
		c.reject("8 MiB", args...)
	}
	if !strings.Contains(c.run("session-history", "--commands", "--json"), `"command":"session-export"`) {
		t.Fatal("missing export attempts")
	}
}

func TestSessionExportInert(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Task 1 First")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	marker := c.cmd("server-state").Dir + "/must-not-exist"
	c.run("task-handoff", "1", fmt.Sprintf(`{"reporter":"Ada","done":["touch %s\r\n<script>bad()</script>\n![x](https://example.invalid)"],"remaining":[],"decisions":[],"uncertainties":[]}`, marker))
	text := c.run("session-export")
	var rendered bytes.Buffer
	if err := goldmark.New(goldmark.WithRendererOptions(html.WithUnsafe())).Convert([]byte(text), &rendered); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rendered.String(), "<script>") || strings.Contains(rendered.String(), "<img") || !strings.Contains(text, "touch "+marker) {
		t.Fatal(text)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
