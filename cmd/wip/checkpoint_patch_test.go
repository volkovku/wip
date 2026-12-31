package main_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func (c editorCLI) patch(event int64, fields string, asJSON bool) string {
	c.t.Helper()
	args := []string{"checkpoint-patch", "-", "--session-id", c.id}
	if asJSON {
		args = append(args, "--json")
	}
	call := c.cmd(args...)
	call.Stdin = strings.NewReader(fmt.Sprintf(`{"reporter":"Lin","revision":1,"if_event_id":%d,%s}`, event, fields))
	return output(c.t, call)
}

func TestCheckpointPatchRecovery(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Task 1 One\n## Task 2 Two")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-start", "1")
	c.run("task-done", "1")
	c.run("task-start", "2")
	first := c.reviewEvent("checkpoint-set", `{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","verified_snapshot":"/missing/passing","verified_digest":"digest-A","task_id":2,"task_snapshot":"https://example.invalid/before","check_refs":["log-A"],"environment":{"TMPDIR":"/var/tmp"},"next_action":"Run tests"}`)
	raw := c.patch(first, `"next_action":"Run checks"`, true)
	var saved rpc.CheckpointConfirmation
	if err := json.Unmarshal([]byte(raw), &saved); err != nil || saved.SessionID != c.id || saved.ProjectID != "editor" || saved.Revision != 1 || saved.EventID <= first || strings.Contains(raw, "log-A") {
		t.Fatal(raw, err)
	}
	if got := c.patch(saved.EventID, `"next_action":null,"blocker":"Interrupted","append_check_refs":["log-A","log-B","log-B"]`, false); !strings.Contains(got, "Checkpoint #") {
		t.Fatal(got)
	}
	c.reject("checkpoint-set", "task-done", "2")
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	var show rpc.CheckpointResult
	if err := json.Unmarshal([]byte(c.run("checkpoint-show", "--json")), &show); err != nil {
		t.Fatal(err)
	}
	want := &rpc.CheckpointReport{Reporter: "Lin", Revision: 1, IfEventID: saved.EventID, BaseCommit: "base", InitialSnapshot: "/missing/start", VerifiedSnapshot: "/missing/passing", VerifiedDigest: "digest-A", TaskID: 2, TaskSnapshot: "https://example.invalid/before", CheckRefs: []string{"log-A", "log-B"}, Environment: map[string]string{"TMPDIR": "/var/tmp"}, Blocker: "Interrupted"}
	if !reflect.DeepEqual(show.Report, want) || !reflect.DeepEqual(c.exportSession().Checkpoint.Report, want) {
		t.Fatal(show)
	}
	ctx := c.context()
	if ctx.Action != "blocked" || ctx.Checkpoint.EventID != show.EventID || ctx.Source.Digest != "digest-A" {
		t.Fatal(ctx)
	}
	history := c.namedHistory()
	last := history.Events[len(history.Events)-1]
	if last.Kind != "checkpoint-set" || !reflect.DeepEqual(last.Checkpoint, want) {
		t.Fatal(last)
	}
	c.patch(show.EventID, `"blocker":null,"next_action":"Continue","task_id":null,"task_snapshot":null,"environment":{}`, true)
	if got := c.exportSession().Checkpoint.Report; got.Blocker != "" || got.TaskID != 0 || got.TaskSnapshot != "" || len(got.Environment) != 0 || got.NextAction != "Continue" {
		t.Fatal(got)
	}
	c.run("task-done", "2")
}

func TestCheckpointPatchRejection(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Task 1 One")
	defer output(t, c.cmd("server-stop"))
	first := c.saveSnapshot(0, "A")
	reject := func(raw string) {
		t.Helper()
		cmd := c.cmd("checkpoint-patch", "-", "--session-id", c.id)
		cmd.Stdin = strings.NewReader(raw)
		if out, err := cmd.CombinedOutput(); err == nil || strings.Contains(string(out), "private") {
			t.Fatal(string(out), err)
		}
	}
	prefix := fmt.Sprintf(`{"revision":1,"reporter":"Lin","if_event_id":%d`, first)
	reject(prefix + `,"next_action":"Continue"}`)
	c.run("plan-approve", "--revision", "1")
	before := c.run("session-history", "--json")
	for _, fields := range []string{"", `,"base_commit":"private"`, `,"initial_snapshot":"private"`, `,"verified_digest":"B"`, `,"verified_snapshot":null,"verified_digest":null`, `,"task_id":1`, `,"task_id":null,"task_snapshot":"private"`, `,"task_id":99,"task_snapshot":"private"`, `,"next_action":null`, `,"blocker":"private"`, `,"next_action":"  "`, `,"next_action":"\u001b"`, `,"environment":{"API_TOKEN":"private"}`, `,"append_check_refs":null`, `,"append_check_refs":[""]`, `,"next_action":"private","next_action":"again"`, `,"next_action":"\ud800"`} {
		reject(prefix + fields + "}")
	}
	reject(prefix + `,"next_action":"private"}{}`)
	reject(prefix + `,"next_action":"` + "\xff" + `"}`)
	reject(strings.Replace(prefix, `"revision":1`, `"revision":2`, 1) + `,"next_action":"private"}`)
	raw := prefix + `,"next_action":"Go"}`
	reject(raw + strings.Repeat(" ", 1<<20+1-len(raw)))
	reject(prefix + `,"next_action":"` + strings.Repeat("&", 180000) + `"}`)
	if c.run("session-history", "--json") != before || c.context().Checkpoint.EventID != first {
		t.Fatal("rejected patch changed workflow")
	}
	log := c.run("session-history", "--commands", "--json")
	if strings.Contains(log, "private") || !strings.Contains(log, "checkpoint-patch") {
		t.Fatal(log)
	}
	cmd := c.cmd("checkpoint-patch", "-", "--session-id", c.id)
	cmd.Stdin = strings.NewReader(raw + strings.Repeat(" ", 1<<20-len(raw)))
	output(t, cmd)
}

func TestCheckpointPatchSupersededSource(t *testing.T) {
	c := reviewSetup(t)
	defer output(t, c.cmd("server-stop"))
	c.run("task-done", "2")
	event := c.saveSnapshot(0, "A")
	c.run("session-verify", strings.Replace(earlyPass, "./ui", "./...", 1))
	review := c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
	c.run("correction-add", reviewBatch(review))
	c.run("correction-check", correctionPass(review, 2, "second"))
	c.run("correction-check", correctionPass(review, 1, "first"))
	if c.context().Source.Digest != "B" {
		t.Fatal("correction failed to replace source")
	}
	cmd := c.cmd("checkpoint-patch", "-", "--session-id", c.id)
	cmd.Stdin = strings.NewReader(fmt.Sprintf(`{"reporter":"Lin","revision":1,"if_event_id":%d,"next_action":"Run checks"}`, event))
	failure(t, cmd, "source")
	if ctx := c.context(); ctx.Source.Digest != "B" || ctx.Checkpoint.EventID != event {
		t.Fatal(ctx)
	}
	c.patch(event, `"verified_digest":"B","verified_snapshot":"/missing/B"`, true)
	if c.context().Source.Digest != "B" {
		t.Fatal("wrong source")
	}
}
