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
	run("server-stop")
}
