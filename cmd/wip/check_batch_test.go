package main_test

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

const batchPass = `{"reporter":"Ada","name":"Build","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z","evidence":["/missing/log"]}`

func batchDocument(key, reports string) string {
	return fmt.Sprintf(`{"key":%q,"revision":1,"source_revision":"base","source_digest":"A","reports":[%s]}`, key, reports)
}

func (c editorCLI) batchCommand(raw string, flags ...string) *exec.Cmd {
	args := append([]string{"check-batch", "-", "--session-id", c.id}, flags...)
	call := c.cmd(args...)
	call.Stdin = strings.NewReader(raw)
	return call
}

func (c editorCLI) batch(raw string, flags ...string) rpc.CheckBatchResult {
	c.t.Helper()
	var result rpc.CheckBatchResult
	response := output(c.t, c.batchCommand(raw, append(flags, "--json")...))
	if err := json.Unmarshal([]byte(response), &result); err != nil || result.SessionID != c.id || result.Revision != 1 || result.ProjectID != "editor" {
		c.t.Fatal(response, err)
	}
	return result
}

func TestCheckBatchSessionReplay(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Checks\n- Build\n- Race\n- Docs\n## Task 1 One")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.saveSnapshot(0, "A")
	race := strings.NewReplacer("Ada", "Lin", "Build", "Race", "passed", "failed").Replace(batchPass)
	docs := strings.Replace(batchPass, "Build", "Docs", 1)
	raw := batchDocument("private-first", strings.Join([]string{batchPass, race, docs}, ","))
	first := c.batch(raw)
	if len(first.Items) != 3 || first.Version != nil || first.TaskID != nil {
		t.Fatal(first)
	}
	history := c.namedHistory().Events
	events := history[len(history)-3:]
	for i, actor := range []string{"Ada", "Lin", "Ada"} {
		event, item := events[i], first.Items[i]
		if event.Actor != actor || event.Kind != "session-verify" || event.InvocationID != events[0].InvocationID || item.Position != i+1 || event.ID != item.EventID || event.CheckReport.Outcome != []string{"passed", "failed", "passed"}[i] || !reflect.DeepEqual(event.StepID, item.StepID) || item.StepID == nil {
			t.Fatal(event, item)
		}
	}
	ctx := c.view("verify")
	if ctx.Checks.Pending != 1 || ctx.Checks.First.Name != "Race" || ctx.Checks.First.Outcome != "failed" || ctx.Action != "verify" {
		t.Fatal(ctx)
	}
	c.reject("checks", "session-review", bindSnapshot(approvalReport, "A"))
	c.reject("checks", "session-finish")
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	if got := c.batch(raw); !reflect.DeepEqual(got, first) || !reflect.DeepEqual(history, c.namedHistory().Events) {
		t.Fatal(got)
	}
	failure(t, c.batchCommand(strings.Replace(raw, "Lin", "Bob", 1)), "conflict")
	if got := output(t, c.batchCommand(batchDocument("retry", strings.Replace(race, "failed", "passed", 1)))); !strings.Contains(got, "passed") || !strings.Contains(got, "#") {
		t.Fatal(got)
	}
	c.expectNext("review")
	c.run("session-review", bindSnapshot(approvalReport, "A"))
	c.run("session-finish")
	if got := c.batch(raw); !reflect.DeepEqual(got, first) {
		t.Fatal(got)
	}
	log := c.run("session-history", "--commands", "--json")
	if strings.Contains(log, "private-first") || strings.Contains(log, "/missing/log") || !strings.Contains(log, `"check-batch":4`) || !strings.Contains(log, `"check-batch":1`) {
		t.Fatal(log)
	}
}

func TestCheckBatchTaskScope(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Task 1 One\n### Checks\n- Build\n### Criterion 1\nCorrect")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-start", "1")
	c.saveSnapshot(0, "A")
	version := c.context().Task.Version
	flags := []string{"--task-id", "1", "--if-version", fmt.Sprint(version)}
	criterion := strings.Replace(batchPass, `"name":"Build"`, `"name":"Build","criterion_id":1`, 1)
	raw := batchDocument("task", batchPass+","+criterion)
	before := c.run("session-history", "--json")
	for _, bad := range []string{
		batchDocument("bad", batchPass+","+strings.Replace(batchPass, "Build", "private", 1)),
		batchDocument("bad", batchPass+","+batchPass),
		batchDocument("bad", batchPass+","+strings.Replace(criterion, `"name":"Build"`, `"name":"private","name":"Build"`, 1)),
		batchDocument("bad", criterion+","+strings.Replace(criterion, "Build", "Other", 1)),
		batchDocument("bad", batchPass+","+strings.Replace(criterion, `"criterion_id":1`, `"criterion_id":2`, 1)),
		batchDocument("bad", batchPass+","+strings.Replace(criterion, `"criterion_id":1`, `"source_digest":"private"`, 1)),
		batchDocument("bad", batchPass+","+strings.Replace(criterion, "passed", "invalidated", 1)),
		batchDocument("bad", batchPass+","+strings.Replace(criterion, "passed", "private", 1)),
	} {
		call := c.batchCommand(bad, flags...)
		if out, err := call.CombinedOutput(); err == nil || !strings.Contains(string(out), "item 2") || strings.Contains(string(out), "private") {
			t.Fatal(string(out), err)
		}
	}
	for _, bad := range []string{
		strings.Replace(raw, `"source_digest":"A"`, `"source_digest":"B"`, 1), strings.Replace(raw, `"revision":1`, `"revision":2`, 1),
		strings.Replace(raw, `"key":"task"`, `"key":"task","key":"private"`, 1), raw + "{}", raw + strings.Repeat(" ", 1<<20+1-len(raw)),
		batchDocument("empty", ""), batchDocument("too-many", strings.Repeat(batchPass+",", 64)+batchPass),
	} {
		call := c.batchCommand(bad, flags...)
		if out, err := call.CombinedOutput(); err == nil || strings.Contains(string(out), "private") {
			t.Fatal(string(out), err)
		}
	}
	failure(t, c.batchCommand(raw, "--task-id", "1"), "version")
	failure(t, c.batchCommand(raw, "--if-version", "1"), "task")
	failure(t, c.batchCommand(raw, "--task-id", "2", "--if-version", "1"), "task")
	if c.run("session-history", "--json") != before || c.context().Task.Version != version {
		t.Fatal("batch rejection wrote evidence")
	}
	log := c.namedHistory("--commands").Commands
	var clientRejects int
	for _, row := range log.Rows {
		if row.Command == "check-batch" && row.Origin == "client" && row.Outcome == "rejected" {
			clientRejects++
		}
	}
	if clientRejects < 6 {
		t.Fatal("missing input rejection invocations", clientRejects)
	}
	raw = strings.Replace(raw, `"/missing/log"`, `"/missing/log<界&"`, 1)
	raw += strings.Repeat(" ", 1<<20-len(raw))
	result := c.batch(raw, flags...)
	if result.TaskID == nil || *result.TaskID != 1 || len(result.Items) != 2 || result.Version == nil || *result.Version != result.Items[1].EventID {
		t.Fatal(result)
	}
	if got := c.run("task-show", "1", "--json"); strings.Count(got, `"outcome":"passed"`) != 2 || !strings.Contains(got, `"criterion_id":1`) {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(result, c.batch(raw, flags...)) {
		t.Fatal("lost response")
	}
	failure(t, c.batchCommand(batchDocument("retry", batchPass), flags...), "version")
	flags[3] = fmt.Sprint(*result.Version)
	invalid := c.batch(batchDocument("invalidate", strings.Replace(batchPass, "passed", "invalidated", 1)), flags...)
	if invalid.Items[0].StepID != nil {
		t.Fatal(invalid)
	}
	c.reject("Build", "task-done", "1")
	flags[3] = fmt.Sprint(*invalid.Version)
	c.batch(batchDocument("retry", batchPass), flags...)
	c.run("task-done", "1")
	if got := c.run("session-export", "--json"); !strings.Contains(got, `"criterion_id":1`) || !strings.Contains(got, "/missing/log") {
		t.Fatal(got)
	}
}

func TestCheckBatchExportParity(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Checks\n- Build\n- Docs\n## Task 1 One")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	event := c.saveSnapshot(0, "A")
	c.run("checkpoint-set", fmt.Sprintf(`{"reporter":"Ada","revision":1,"if_event_id":%d,"base_commit":"base","initial_snapshot":"/missing/start","check_refs":[],"environment":{},"next_action":"Run checks"}`, event))
	docs := strings.Replace(batchPass, "Build", "Docs", 1)
	c.batch(batchDocument("first", batchPass+","+docs))
	first := c.exportSession()
	for _, item := range []string{batchPass, docs} {
		c.run("session-verify", strings.TrimSuffix(item, "}")+`,"revision":1,"source_revision":"base","source_digest":"A"}`)
	}
	second := c.exportSession()
	if !reflect.DeepEqual(first.CurrentSource, second.CurrentSource) || first.Next.Action != "review" || second.Next.Action != "review" {
		t.Fatal(first.Next, second.Next)
	}
	checks := func(report rpc.SessionExport) []*rpc.CheckReport {
		var current []*rpc.CheckReport
		for _, entry := range report.Evidence {
			if entry.Current && entry.Check != nil {
				current = append(current, entry.Check)
			}
		}
		return current
	}
	if len(checks(first)) != 2 || !reflect.DeepEqual(checks(first), checks(second)) {
		t.Fatal("different exported evidence")
	}
}
