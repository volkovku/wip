package main_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

const linkPlan = `# Preserve link selection across resize

## Requirement 1
Keep navigation local.

## Checks
- go test ./...

## Task 3 Preserve the selected link
Keep the second occurrence selected.

### Requirement 2
Distinguish links with the same target.

### Examples
Select the second link, then resize the terminal.

### Criterion 1
The second link stays highlighted while visible.

### Checks
- Check the highlight and counter.
`

func TestPlanImport(t *testing.T) {
	cmd, db := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", " ader ", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	if err := os.WriteFile(cmd("server-state").Dir+"/plan.md", []byte(linkPlan), 0600); err != nil {
		t.Fatal(err)
	}
	got := run("plan-import", "--session-id", strings.ToUpper(id), "plan.md", "--json")
	want := fmt.Sprintf(`{"session_id":"%s","project_id":" ader ","revision":1,"approval":"pending"}`, id)
	if got != want+"\n" {
		t.Fatalf("import %q, want %q", got, want)
	}
	var size int
	err := db.QueryRow(`SELECT i.response_bytes FROM command_invocations i JOIN events e USING(session_id,invocation_id)
 JOIN sessions s USING(session_id) WHERE s.session_id=? AND s.issue_value='goal' AND e.kind='plan-imported'
 AND e.revision=1 AND i.command='plan-import' AND i.outcome='succeeded' AND i.origin='server'
 AND e.recorded_at=s.last_activity_at AND e.recorded_at>s.started_at AND i.started_at<=e.recorded_at
 AND i.finished_at>=e.recorded_at AND i.duration_ms>=0`, id).Scan(&size)
	if err != nil || size != len(want) {
		t.Fatalf("invocation size %d: %v", size, err)
	}
	if got := run("step-start", "Review", "--session-id", id, "--task-id", "3"); got != "1\n" {
		t.Fatal(got)
	}
	if got := run("plan-reject", "--session-id", id, "--revision", "1", "--reason", "Specify which occurrence stays selected.", "--actor", "reviewer"); got != "1 rejected\n" {
		t.Fatal(got)
	}
	if got := run("plan-preview", "--session-id", id); !strings.Contains(got, "Specify which occurrence stays selected.") {
		t.Fatal(got)
	}
	if got := run("plan-reject", "--session-id", id, "--revision", "1", "--reason", "  Уточнить\r\n\tmore  ", "--json"); got != strings.Replace(want, "pending", "rejected", 1)+"\n" {
		t.Fatal(got)
	}
	if got := run("plan-approve", "--session-id", id, "--revision", "1"); got != "1 approved\n" {
		t.Fatal(got)
	}
	if got := run("plan-approve", "--session-id", strings.ToUpper(id), "--revision", "1", "--actor", " reviewer ", "--json"); got != strings.Replace(want, "pending", "approved", 1)+"\n" {
		t.Fatal(got)
	}
	run("server-stop")
	run("server-start")
	for method, expected := range map[string]string{"plan-preview": "Revision 1 · Approval approved", "plan-export": "<!-- wip: revision 1, approval approved -->"} {
		if got := run(method, "--session-id", id); strings.Contains(got, "Specify which occurrence") || !strings.Contains(got, expected) || !strings.Contains(got, "Distinguish links with the same target.") {
			t.Fatal(got)
		}
	}
	var actors string
	err = db.QueryRow(`SELECT group_concat(e.actor_id) FROM (SELECT * FROM events ORDER BY event_id) e
 JOIN command_invocations i USING(session_id,invocation_id)
 WHERE e.session_id=? AND e.kind='plan-approved' AND e.revision=1 AND i.command='plan-approve'
 AND i.outcome='succeeded' AND i.actor_id=e.actor_id AND e.recorded_at>=i.started_at AND e.recorded_at<=i.finished_at`, id).Scan(&actors)
	if err != nil || actors != "owner, reviewer " {
		t.Fatalf("actors %q: %v", actors, err)
	}
	run("server-stop")
}
