package main_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestVerifiedCheckpointWithOtherSuite(t *testing.T) {
	for _, order := range []string{"before", "after"} {
		t.Run(order, func(t *testing.T) {
			c := newEditor(t, "# Goal\n## Checks\n- Suite\n## Task 1 One")
			defer output(t, c.cmd("server-stop"))
			c.run("plan-approve", "--revision", "1")
			c.run("task-done", "1")
			c.expectNext("verify")
			const pass = `{"reporter":"Ada","revision":1,"name":"Suite","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:01:00Z","source_revision":"base","source_digest":"A"}`
			if order == "before" {
				c.run("session-verify", pass)
				c.expectNext("review")
			}
			c.saveSnapshot(0, "B")
			if order == "after" {
				c.run("session-verify", pass)
			}
			history := c.run("session-history", "--json")
			if !strings.Contains(history, `"kind":"session-verify"`) || !strings.Contains(history, `"source_digest":"A"`) {
				t.Fatal(history)
			}
			c.expectNext("verify")
			c.reject("checks", "session-review", bindSnapshot(approvalReport, "A"))
			c.reject("checks", "session-review", bindSnapshot(approvalReport, "B"))
			c.reject("checks", "session-finish")
		})
	}
}

func TestLateSuiteReportsAcrossRestart(t *testing.T) {
	c := newEditor(t, "# Goal\n## Checks\n- Suite\n## Task 1 One")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	first := c.saveSnapshot(0, "A")
	check := func(actor, outcome, digest string) {
		t.Helper()
		c.run("session-verify", fmt.Sprintf(`{"reporter":%q,"revision":1,"name":"Suite","outcome":%q,"started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:01:00Z","source_revision":"base","source_digest":%q}`, actor, outcome, digest))
	}
	check("Ada", "passed", "A")
	c.run("session-review", bindSnapshot(approvalReport, "A"))
	second := c.saveSnapshot(first, "B")
	check("Ben", "failed", "B")
	check("Ada", "passed", "A")
	c.expectNext("verify")
	if got := c.run("session-status", "--json"); !strings.Contains(got, `"outcome":"failed","reporter":"Ben"`) {
		t.Fatal(got)
	}
	check("Ben", "passed", "B")
	check("Ada", "failed", "A")
	c.expectNext("review")
	c.reject("source", "session-review", bindSnapshot(approvalReport, "A"))
	c.run("session-review", bindSnapshot(approvalReport, "B"))
	third := c.saveSnapshot(second, "B")
	check("Ada", "invalidated", "A")
	output(t, c.cmd("server-stop"))
	url := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc") + "/dashboard/session/" + c.id
	c.expectNext("session-finish")
	if got := c.run("session-status", "--json"); !strings.Contains(got, `"stage":"session-finish"`) || !strings.Contains(got, `"outcome":"passed","reporter":"Ben"`) || strings.Contains(got, `"reporter":"Ada"`) {
		t.Fatal(got)
	}
	if got := c.run("checkpoint-show", "--json"); !strings.Contains(got, `"verified_digest":"B"`) || !strings.Contains(got, `"source_digest":"B"`) || strings.Contains(got, `"review_superseded":true`) {
		t.Fatal(got)
	}
	if got := dashboardPage(t, url, 200, "Run session-finish", "Suite · passed · Ben", "Verified digest · B", "Source digest · B"); strings.Contains(got, "Superseded review") || strings.Contains(got, "Suite · invalidated · Ada") {
		t.Fatal(got)
	}
	check("Ben", "invalidated", "B")
	check("Ada", "passed", "A")
	c.expectNext("verify")
	if got := c.run("session-status", "--json"); !strings.Contains(got, `"outcome":"invalidated","reporter":"Ben"`) {
		t.Fatal(got)
	}
	check("Ben", "passed", "B")
	c.expectNext("session-finish")
	c.saveSnapshot(third, "A")
	c.expectNext("verify")
	if got := c.run("session-status", "--json"); !strings.Contains(got, `"latest_reports":[]`) {
		t.Fatal(got)
	}
	c.reject("checks", "session-review", bindSnapshot(approvalReport, "A"))
	check("Ada", "passed", "A")
	c.expectNext("review")
	c.reject("Review", "session-finish")
	c.run("session-review", bindSnapshot(approvalReport, "A"))
	c.run("session-finish")
}

func TestLateDigestOnlySuite(t *testing.T) {
	c := newEditor(t, "# Goal\n## Checks\n- Suite\n## Task 1 One")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.saveSnapshot(0, "B")
	const pass = `{"reporter":"Ben","revision":1,"name":"Suite","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:01:00Z","source_revision":"base","source_digest":"B"}`
	c.run("session-verify", pass)
	c.run("session-review", bindSnapshot(approvalReport, "B"))
	c.expectNext("session-finish")
	late := strings.Replace(pass, `"source_revision":"base","source_digest":"B"`, `"source_digest":"A"`, 1)
	c.run("session-verify", late)
	c.expectNext("session-finish")
	c.run("session-verify", strings.Replace(late, "passed", "invalidated", 1))
	c.expectNext("session-finish")
	history := c.run("session-history", "--json")
	if strings.Count(history, `"source_digest":"A"`) != 2 || !strings.Contains(history, `"outcome":"invalidated"`) {
		t.Fatal(history)
	}
	c.run("session-verify", strings.Replace(pass, "passed", "invalidated", 1))
	c.expectNext("verify")
	c.run("session-verify", pass)
	c.expectNext("session-finish")
	c.run("session-verify", strings.Replace(pass, `,"source_revision":"base","source_digest":"B"`, "", 1))
	c.expectNext("verify")
}

func TestSuiteInvalidationAcrossSourceFields(t *testing.T) {
	c := newEditor(t, "# Goal\n## Checks\n- Suite\n## Task 1 One")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	const pass = `{"reporter":"Ben","revision":1,"name":"Suite","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:01:00Z"}`
	invalid := strings.Replace(pass, "passed", "invalidated", 1)
	reject := func(report string) {
		t.Helper()
		before := c.run("session-history", "--json")
		c.reject("no current check result to invalidate", "session-verify", report)
		if got := c.run("session-history", "--json"); got != before {
			t.Fatal(got)
		}
	}
	c.run("session-verify", pass)
	c.run("session-verify", invalid)
	reject(invalid)
	c.run("session-verify", bindSnapshot(pass, "A"))
	c.run("session-verify", bindSnapshot(invalid, "B"))
	reject(invalid)
	first := c.saveSnapshot(0, "B")
	current := bindSnapshot(pass, "B")
	late := bindSnapshot(pass, "A")
	forms := []string{
		invalid,
		strings.TrimSuffix(invalid, "}") + `,"source_digest":"B"}`,
		bindSnapshot(invalid, "B"),
	}
	expectState := func(outcome string) {
		t.Helper()
		c.expectNext("verify", `Check #1 \"Suite\" (`+outcome+`).`)
		checks := c.context().Checks
		if checks.Pending != 1 || checks.First == nil || checks.First.Name != "Suite" || checks.First.Outcome != outcome {
			t.Fatal(checks)
		}
	}
	for _, report := range forms {
		c.run("session-verify", current)
		c.run("session-verify", late)
		c.run("session-verify", bindSnapshot(invalid, "A"))
		c.expectNext("review")
		c.run("session-verify", report)
		expectState("invalidated")
		c.run("session-verify", late)
		for _, duplicate := range forms {
			reject(duplicate)
		}
		c.run("session-verify", bindSnapshot(invalid, "A"))
		expectState("invalidated")
	}
	c.run("session-verify", current)
	c.run("session-verify", late)
	c.run("session-verify", strings.TrimSuffix(invalid, "}")+`,"source_digest":""}`)
	expectState("invalidated")
	reject(bindSnapshot(invalid, "B"))
	c.run("session-verify", current)
	second := c.saveSnapshot(first, "A")
	c.run("session-verify", current)
	c.saveSnapshot(second, "B")
	reject(bindSnapshot(invalid, "B"))
	expectState("missing")
}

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
	c := editorCLI{t, cmd, id}
	first := c.saveSnapshot(0, "A")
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
	second := c.saveSnapshot(first, "B")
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
	third := c.saveSnapshot(second, "A")
	run("session-verify", check("Suite", "passed", "A"), "--session-id", id)
	run("session-verify", check("Build", "passed", "A"), "--session-id", id)
	stage("review")
	c.saveSnapshot(third, "B")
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
	dashboardPage(t, url, 200, "Superseded", "Source digest · A", "Source revision · base", "/missing/B")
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
