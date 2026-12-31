package main_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

// Exercise each registered command on the same clean installation. The CLI
// runs with no tools on PATH, including Git. The backup is taken after stop.
func TestReleaseWorkflow(t *testing.T) {
	home, binary, _ := isolated(t)
	data := home + "/data"
	commandFor := func(args ...string) *exec.Cmd {
		c := command(t, binary, home, data, args...)
		c.Env = append(c.Env, "PATH="+home+"/absent")
		return c
	}
	run := func(args ...string) string { t.Helper(); return strings.TrimSpace(output(t, commandFor(args...))) }
	if got := run("server-state"); got != "stopped" {
		t.Fatal(got)
	}
	endpoint := run("server-start")
	if got := run("server-state"); got != "running "+endpoint {
		t.Fatal(got)
	}
	id := run("start-session", "--project-id", "reader", "--issue", "Find duplicate links", "--branch", "demo", "--working-tree", "/absent/tree")
	expected := []string{"session-start"}
	session := func(args ...string) *exec.Cmd {
		expected = append(expected, args[0])
		return commandFor(append(args, "--session-id", id)...)
	}
	call := func(args ...string) string {
		t.Helper()
		return strings.TrimSpace(output(t, session(args...)))
	}
	const plan = "# Reader\n\n## Checks\n- Build\n\n## Unmapped criteria\n- Confirm the fixture\n\n## Task 1 Resize\n"
	for _, action := range []string{"plan-validate", "plan-import"} {
		cmd := session(action, "--stdin")
		cmd.Stdin = strings.NewReader(plan)
		output(t, cmd)
	}
	call("plan-reject", "--revision", "1", "--reason", "Clarify resize")
	call("plan-edit", "--goal", "Keep duplicate links distinct on resize", "--description", "Retain the selected occurrence")
	call("task-add", "--summary", "Temporary")
	call("task-move", "2", "--position", "1")
	call("task-edit", "1", "--details", "Preserve the second link")
	call("dependency-add", "1", "--requires", "2")
	call("dependency-list", "1")
	call("requirement-add", "Keep the target")
	call("requirement-edit", "1", "Keep the occurrence")
	call("requirement-list", "--task-id", "1")
	call("requirement-delete", "1")
	call("example-add", "1", "Wide")
	call("example-edit", "1", "Narrow")
	call("example-list", "1")
	call("example-delete", "1")
	call("criterion-add", "1", "Visible")
	call("criterion-edit", "1", "Highlighted")
	call("criterion-list", "1")
	call("criterion-delete", "1")
	call("check-add", "Focused", "--task-id", "1")
	call("check-list", "--task-id", "1")
	call("check-edit", "Focused", "--new-name", "Resize", "--task-id", "1")
	call("check-delete", "Resize", "--task-id", "1")
	call("dependency-remove", "1", "--requires", "2")
	if got := call("criterion-map", "1", "--task-id", "2", "--revision", "19"); got != "2" {
		t.Fatal(got)
	}
	call("task-delete", "2")
	call("plan-preview")
	call("plan-approve", "--revision", "21")
	if got := call("plan-wait", "--revision", "21"); got != id+" 21 approved" {
		t.Fatal(got)
	}
	call("plan-draft")
	if got := call("plan-show"); !strings.Contains(got, "Revision 21 (approved)\nDraft 22 (pending)") {
		t.Fatal(got)
	}
	call("plan-discard", "--revision", "22")
	call("task-list")
	call("task-show", "1")
	call("task-start", "1")
	call("session-pause", "--reason", "Break")
	reportsUsage := strings.Replace(usageSample, `"revision":1,"task_id":6,"step_id":1`, `"revision":21,"task_id":1`, 1)
	call("usage-add", reportsUsage)
	call("usage-summary")
	call("usage-list")
	call("session-resume")
	call("task-block", "1", "--reason", "Input")
	call("task-unblock", "1")
	call("comment-add", "Keep duplicate URLs distinct")
	call("decision-add", "Remember the ordinal", "--task-id", "1", "--reason", "Duplicate URLs")
	step := call("step-start", "Inspect")
	call("step-finish", step, "--outcome", "succeeded")

	// Each report interface accepts an object and stdin. Neither malformed
	// input nor a missing field may produce a workflow event.
	reports := func(payload string, args ...string) {
		t.Helper()
		before := call("session-history", "--json")
		for _, input := range []string{"{", "{}"} {
			value := input
			if input == "{" {
				value = "-"
			}
			c := session(append(args, value)...)
			if value == "-" {
				c.Stdin = strings.NewReader(input)
			}
			if out, err := c.Output(); err == nil || len(out) != 0 {
				t.Fatalf("%v accepted %q: %s", args, input, out)
			}
		}
		if after := call("session-history", "--json"); after != before {
			t.Fatalf("invalid %v changed history", args)
		}
		call(append(args, payload)...)
		c := session(append(args, "-")...)
		c.Stdin = strings.NewReader(payload)
		output(t, c)
	}
	call("checkpoint-set", `{"reporter":"Ada","revision":21,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","check_refs":[],"environment":{},"next_action":"Run checks"}`)
	call("checkpoint-show")
	reports(`{"reporter":"Ada","done":["fixture"],"remaining":[],"decisions":[],"uncertainties":[]}`, "task-handoff", "1")
	const check = `{"reporter":"Ada","revision":21,"name":"Build","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:01:00Z","evidence":["/absent/log"]}`
	reports(check, "task-check", "1")
	call("task-done", "1")
	call("task-reopen", "1", "--reason", "Repeat the resize")
	call("task-done", "1")
	event := func(args ...string) int64 {
		t.Helper()
		var result rpc.ReviewActivityResult
		if err := json.Unmarshal([]byte(call(append(args, "--json")...)), &result); err != nil || result.EventID <= 0 {
			t.Fatal(err, result)
		}
		return result.EventID
	}
	request := event("task-review", "1", strings.Replace(earlyRequest, `"revision":1`, `"revision":21`, 1))
	reply := reviewReply(request, "A", "changes_requested", `["Missing first case","Missing second case"]`)
	decision := event("task-review", "1", strings.Replace(reply, `"revision":1`, `"revision":21`, 1))
	call("correction-add", strings.Replace(reviewBatch(decision), `"revision":1`, `"revision":21`, 1))
	for _, item := range []struct {
		finding int
		name    string
	}{{2, "second"}, {1, "first"}} {
		call("correction-check", strings.Replace(correctionPass(decision, item.finding, item.name), `"revision":1`, `"revision":21`, 1))
	}
	request = event("task-review", "1", `{"reporter":"Ada","revision":21,"source_revision":"base","source_digest":"B","risk":"Check <resize> selection"}`)
	call("task-review", "1", strings.Replace(reviewReply(request, "B", "approved", "[]"), `"revision":1`, `"revision":21`, 1))
	var checkpoint rpc.CheckpointResult
	if err := json.Unmarshal([]byte(call("checkpoint-show", "--json")), &checkpoint); err != nil {
		t.Fatal(err)
	}
	patch := session("checkpoint-patch", "-")
	patch.Stdin = strings.NewReader(fmt.Sprintf(`{"reporter":"Ada","revision":21,"if_event_id":%d,"verified_snapshot":"/missing/B","verified_digest":"B"}`, checkpoint.EventID))
	output(t, patch)
	batch := session("check-batch", "-")
	batch.Stdin = strings.NewReader(`{"key":"build-B","revision":21,"source_revision":"base","source_digest":"B","reports":[` + batchPass + `]}`)
	output(t, batch)
	reports(bindSnapshot(check, "B"), "session-verify")
	reports(`{"reporter":"Bo","revision":21,"decision":"approved","findings":[],"source_revision":"base","source_digest":"B"}`, "session-review")
	call("session-finish")
	if got := call("session-next", "--json"); !strings.Contains(got, `"action":"finished"`) {
		t.Fatal(got)
	}
	verify := func() []string {
		t.Helper()
		if got := run("project-list"); !strings.Contains(got, "reader") {
			t.Fatal(got)
		}
		if got := run("session-list", "--project-id", "reader"); !strings.Contains(got, id) {
			t.Fatal(got)
		}
		return []string{call("session-status", "--json"), call("session-context", "--json"), call("session-export", "--json"), call("plan-export", "--revision", "1"), call("plan-export"), call("session-history", "--json")}
	}
	var stats rpc.SessionStats
	if err := json.Unmarshal([]byte(call("session-stats", "--json")), &stats); err != nil || stats.FinishedAt == nil || stats.Work == nil || stats.ActiveUS == nil || stats.OutsideUS == 0 || stats.Coverage != "partial" {
		t.Fatal(stats, err)
	}
	if len(stats.Commands.Scopes) != 4 || stats.Commands.Scopes[3].Count != 0 {
		t.Fatal(stats.Commands)
	}
	if got := call("session-stats"); !strings.Contains(got, "Active work") || !strings.Contains(got, "Outside wall") || strings.Contains(got, "/absent/log") {
		t.Fatal(got)
	}
	before := verify()
	dashboardPage(t, strings.TrimSuffix(endpoint, "/rpc")+"/dashboard/session/"+id, 200, "1 of 1 complete")
	dashboardPage(t, strings.TrimSuffix(endpoint, "/rpc")+"/dashboard/session/"+id+"/activity", 200, "/absent/log", "Remember the ordinal")
	log := func() []rpc.CommandCall {
		t.Helper()
		var h rpc.History
		raw := call("session-history", "--commands", "--json")
		if err := json.Unmarshal([]byte(raw), &h); err != nil || h.Commands == nil {
			t.Fatal(err, raw)
		}
		return h.Commands.Rows
	}
	rows := log()
	var names []string
	for _, row := range rows {
		names = append(names, row.Command)
		if row.Outcome != "succeeded" && row.Outcome != "rejected" {
			t.Fatalf("unfinished or failed call: %+v", row)
		}
	}
	if !slices.Equal(names, expected[:len(expected)-1]) {
		t.Fatalf("command log %v, want %v", names, expected[:len(expected)-1])
	}
	for _, line := range strings.Split(run("--help"), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || !strings.HasPrefix(line, "  ") || strings.HasPrefix(fields[0], "-") {
			continue
		}
		name := fields[0]
		if !strings.Contains(name, "-") {
			continue
		}
		switch name {
		case "server-start", "server-stop", "server-state", "password-set", "password-status", "password-clear", "project-list", "session-list":
		default:
			if !slices.Contains(names, name) {
				t.Errorf("unexercised command %s", name)
			}
		}
	}
	run("server-stop")
	if got := run("server-state"); got != "stopped" {
		t.Fatal(got)
	}
	backup, err := os.ReadFile(data + "/wip/wip.db")
	if err != nil {
		t.Fatal(err)
	}
	data = home + "/restored"
	if err := os.MkdirAll(data+"/wip", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(data+"/wip/wip.db", backup, 0600); err != nil {
		t.Fatal(err)
	}
	run("server-start")
	var restoredStats rpc.SessionStats
	if err := json.Unmarshal([]byte(call("session-stats", "--json")), &restoredStats); err != nil || restoredStats.WallUS != stats.WallUS || !reflect.DeepEqual(restoredStats.ActiveUS, stats.ActiveUS) || restoredStats.OutsideUS != stats.OutsideUS {
		t.Fatal(restoredStats, err)
	}
	if restoredStats.Commands.Scopes[3].Count != 3 || !reflect.DeepEqual(restoredStats.Counts, stats.Counts) {
		t.Fatal(restoredStats.Commands, restoredStats.Counts)
	}
	if after := verify(); !slices.Equal(before, after) {
		t.Fatal("restore changed session identity, revisions, history or evidence")
	}
	if restored := log(); len(restored) <= len(rows) || !reflect.DeepEqual(restored[:len(rows)], rows) {
		t.Fatal("restore changed command history")
	}
	run("server-stop")
}

// The editor, session commands and note handlers all share the same journal.
// Rejecting input locally must not run the operation or drop its task scope.
func TestReleaseInvocationScopes(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { t.Helper(); return strings.TrimSpace(output(t, cmd(args...))) }
	id := run("session-start", "--project-id", "reader", "--issue", "Reader", "--branch", "demo", "--working-tree", "/missing")
	call := func(args ...string) string { t.Helper(); return run(append(args, "--session-id", id)...) }
	call("task-add", "--summary", "First")
	call("task-add", "--summary", "Second")
	call("dependency-add", "2", "--requires", "1")
	call("requirement-add", "Preserve text", "--task-id", "2")
	call("criterion-add", "2", "Show selected item")
	before := call("session-history", "--json")
	for _, args := range [][]string{
		{"requirement-add", " ", "--task-id", "2"},
		{"dependency-add", "2", "--requires", "bad"},
		{"criterion-add", "2", " "},
		{"decision-add", " ", "--task-id", "2"},
	} {
		if out, err := cmd(append(args, "--session-id", id)...).Output(); err == nil || len(out) != 0 {
			t.Fatal(args, string(out), err)
		}
	}
	if after := call("session-history", "--json"); after != before {
		t.Fatal("rejected edits changed events")
	}
	call("dependency-list", "2")
	call("requirement-list", "--task-id", "2")
	call("criterion-list", "2")
	call("session-pause", "--actor", "Pat")
	call("session-resume", "--actor", "Bo")
	log := func(filter ...string) []rpc.CommandCall {
		t.Helper()
		var h rpc.History
		if err := json.Unmarshal([]byte(call(append([]string{"session-history", "--commands", "--json"}, filter...)...)), &h); err != nil || h.Commands == nil {
			t.Fatal(err)
		}
		return h.Commands.Rows
	}
	rows := log("2")
	var names []string
	for _, row := range rows {
		names = append(names, row.Command)
		if row.Outcome == "rejected" && (row.Origin != "client" || row.ResponseBytes != nil) {
			t.Fatalf("bad local rejection %+v", row)
		}
	}
	want := []string{"task-add", "dependency-add", "requirement-add", "criterion-add", "requirement-add", "dependency-add", "criterion-add", "decision-add", "dependency-list", "requirement-list", "criterion-list"}
	if !slices.Equal(names, want) {
		t.Fatalf("task 2 calls %v, want %v", names, want)
	}
	for _, row := range rows[4:8] {
		if row.Outcome != "rejected" {
			t.Fatalf("expected rejection %+v", row)
		}
	}
	all := log()
	if len(all) < 3 || all[len(all)-3].Actor != "Pat" || all[len(all)-2].Actor != "Bo" {
		t.Fatalf("missing actors: %+v", all)
	}
	run("server-stop")
}
