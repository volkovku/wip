package main_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestFinalReviewSource(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "a", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Checks\n- Suite\n- Build\n## Task 1 One"), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "1")
	run("task-done", "1", "--session-id", id)
	run("checkpoint-set", `{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","verified_snapshot":"/missing/A","verified_digest":"A","check_refs":[],"environment":{},"next_action":"Run tests"}`, "--session-id", id)
	check := func(name, outcome, digest string) string {
		return fmt.Sprintf(`{"reporter":"Ada","revision":1,"name":%q,"outcome":%q,"started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:01:00Z","source_revision":"base","source_digest":%q}`, name, outcome, digest)
	}
	review := func(digest string) string {
		return fmt.Sprintf(`{"reporter":"Lin","revision":1,"decision":"approved","findings":[],"source_revision":"base","source_digest":%q}`, digest)
	}
	stage := func(want string) {
		t.Helper()
		for _, cmdName := range []string{"session-next", "session-status"} {
			if got := run(cmdName, "--session-id", id, "--json"); !strings.Contains(got, `:"`+want+`"`) {
				t.Fatal(got)
			}
		}
	}
	stage("verify")
	run("session-verify", check("Build", "passed", "A"), "--session-id", id)
	run("session-verify", check("Suite", "passed", "A"), "--session-id", id)
	stage("review")
	run("session-review", review("A"), "--session-id", id)
	stage("session-finish")
	run("session-verify", check("Suite", "invalidated", "A"), "--session-id", id)
	stage("verify")
	run("session-verify", check("Suite", "passed", "B"), "--session-id", id)
	stage("verify")
	run("session-verify", check("Build", "passed", "B"), "--session-id", id)
	stage("review")
	before := run("session-history", "--session-id", id, "--json")
	failure(t, cmd("session-review", review("A"), "--session-id", id), "source")
	failure(t, cmd("session-review", approvalReport, "--session-id", id), "source")
	failure(t, cmd("session-verify", strings.Replace(check("Suite", "passed", "B"), "base", "other", 1), "--session-id", id), "source revision")
	failure(t, cmd("session-finish", "--session-id", id), "Review")
	if got := run("session-history", "--session-id", id, "--json"); got != before {
		t.Fatal(got)
	}
	run("server-stop")
	run("server-start")
	stage("review")
	run("session-review", review("B"), "--session-id", id)
	stage("session-finish")
	run("session-verify", check("Suite", "passed", "A"), "--session-id", id)
	run("session-verify", check("Build", "passed", "A"), "--session-id", id)
	stage("review")
	run("session-verify", check("Suite", "passed", "B"), "--session-id", id)
	run("session-verify", check("Build", "passed", "B"), "--session-id", id)
	stage("review")
	run("session-verify", strings.Replace(check("Build", "passed", "B"), `,"source_revision":"base","source_digest":"B"`, "", 1), "--session-id", id)
	stage("verify")
	run("session-verify", check("Build", "passed", "B"), "--session-id", id)
	run("session-review", review("B"), "--session-id", id)
	run("session-finish", "--session-id", id)
	run("server-stop")
}

func TestReviewSourceRecovery(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "a", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Task 1 One"), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "1")
	run("task-done", "1", "--session-id", id)
	run("session-review", approvalReport, "--session-id", id)
	checkpoint := `{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","verified_snapshot":"/missing/A","verified_digest":"A","check_refs":[],"environment":{},"next_action":"Review"}`
	var result struct {
		EventID int64 `json:"event_id"`
	}
	if got := run("checkpoint-set", checkpoint, "--session-id", id, "--json"); json.Unmarshal([]byte(got), &result) != nil || result.EventID <= 0 {
		t.Fatal(got)
	}
	failure(t, cmd("session-finish", "--session-id", id), "Review")
	run("session-review", `{"reporter":"Lin","revision":1,"decision":"approved","findings":[],"source_revision":"base","source_digest":"A"}`, "--session-id", id)
	next := strings.Replace(checkpoint, `"if_event_id":0`, fmt.Sprintf(`"if_event_id":%d`, result.EventID), 1)
	run("checkpoint-set", strings.ReplaceAll(next, "A\"", "B\""), "--session-id", id)
	failure(t, cmd("session-finish", "--session-id", id), "Review")
	run("server-stop")
	url := strings.TrimSuffix(strings.TrimSpace(run("server-start")), "/rpc") + "/dashboard/session/" + id
	for _, name := range []string{"checkpoint-show", "session-history"} {
		if got := run(name, "--session-id", id); !strings.Contains(got, "Source digest A") || !strings.Contains(got, "Source revision base") || !strings.Contains(got, "/missing/B") {
			t.Fatal(got)
		}
	}
	if got := run("checkpoint-show", "--session-id", id, "--json"); !strings.Contains(got, `"review_superseded":true`) || !strings.Contains(got, `"source_digest":"A"`) {
		t.Fatal(got)
	}
	dashboardPage(t, url+"?view=commands", 200, "Superseded", "Source digest · A", "Source revision · base", "/missing/B")
	run("session-review", `{"reporter":"Lin","revision":1,"decision":"approved","findings":[],"source_revision":"base","source_digest":"B"}`, "--session-id", id)
	run("session-finish", "--session-id", id)
	run("server-stop")
}

func TestReviewRequiresBoundChecks(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "a", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Checks\n- Build\n## Task 1 One"), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "1")
	run("task-done", "1", "--session-id", id)
	run("session-verify", `{"reporter":"Ada","revision":1,"name":"Build","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:01:00Z"}`, "--session-id", id)
	before := run("session-history", "--session-id", id, "--json")
	failure(t, cmd("session-review", `{"reporter":"Lin","revision":1,"decision":"approved","findings":[],"source_revision":"base","source_digest":"A"}`, "--session-id", id), "checks")
	if got := run("session-history", "--session-id", id, "--json"); got != before {
		t.Fatal(got)
	}
	run("session-review", approvalReport, "--session-id", id)
	run("session-finish", "--session-id", id)
	run("server-stop")
}
