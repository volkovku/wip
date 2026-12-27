package main_test

import (
	"os"
	"strings"
	"testing"
)

func TestSessionNext(t *testing.T) {
	cmd, db := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "Issue\nextra", "--branch", "main", "--working-tree", "/missing"))
	check := func(goal, revision, approval, action, actor, reason string, total string) {
		t.Helper()
		want := `{"session_id":"` + id + `","project_id":"ader","revision":` + revision + `,"approval":` + approval + `,"goal":"` + goal + `","completed":0,"total":` + total + `,"action":"` + action + `","actor":"` + actor + `","reason":"` + reason + `","task_id":null,"summary":null}` + "\n"
		for range 2 {
			if got := run("session-next", "--session-id", id, "--json"); got != want {
				t.Fatalf("next: %s", got)
			}
			if got := run("session-next", "--session-id", id); !strings.Contains(got, reason) || !strings.Contains(got, goal) {
				t.Fatal(got)
			}
		}
	}
	check("Issue", "null", "null", "import", "agent", "Import a plan", "0")
	file := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(file, []byte("# Links\n## Task 3 Resize\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", file, "--session-id", id)
	check("Links", "1", `"pending"`, "approve", "owner", "Approve revision 1", "1")
	for _, reason := range []string{"old", "Keep the second link"} {
		run("plan-reject", "--session-id", id, "--revision", "1", "--reason", reason)
	}
	check("Links", "1", `"rejected"`, "correct", "agent", "Correct revision 1. Keep the second link", "1")
	var count int
	if err := db.QueryRow("SELECT count(*) FROM command_invocations WHERE command='session-next' AND outcome='succeeded' AND session_id=?", id).Scan(&count); err != nil || count != 12 {
		t.Fatal(count, err)
	}
	output(t, cmd("server-stop"))
}

func TestLongTaskRecommendationText(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "Goal", "--branch", "main", "--working-tree", "/missing"))
	file := cmd("server-state").Dir + "/plan.md"
	title := strings.Repeat("<", 730000)
	if err := os.WriteFile(file, []byte("# Links\n## Task 3 "+title+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", file, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "1")
	want := "Links · 0/1 tasks complete\nAgent · Start #3 " + title[:1024] + "…\nDetails available via wip task-show 3 --session-id " + id + "\n"
	if got := run("session-next", "--session-id", id); got != want {
		t.Fatalf("recommendation length %d, want %d", len(got), len(want))
	}
	run("server-stop")
}
