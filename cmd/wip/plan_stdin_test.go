package main_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestPlanStdin(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "")
	defer output(t, c.cmd("server-stop"))
	plan := strings.Replace(linkPlan, "\n\n## Requirement 1", "\n\nResize without moving focus.\n\n## Requirement 1", 1) + `
## Task 4 Verify
### Requires
- 3

### Criterion 2
The selected link opens.

### Checks
- Open link
`
	stream := func(action, body string) string {
		cmd := c.cmd(action, "--session-id", c.id, "--stdin", "--json")
		cmd.Stdin = strings.NewReader(body)
		return output(t, cmd)
	}
	before := c.run("session-history", "--json")
	if got := stream("plan-validate", plan); !strings.Contains(got, `"status":"ready"`) || c.run("session-history", "--json") != before {
		t.Fatal(got)
	}
	if got := stream("plan-import", plan); !strings.Contains(got, `"revision":1,"approval":"pending"`) {
		t.Fatal(got)
	}
	if history := c.run("session-history", "--json"); strings.Count(history, `"kind":"plan-imported"`) != 1 {
		t.Fatal(history)
	}
	validation := c.run("plan-validate", "--json")
	for _, part := range []string{`"status":"ready"`, `"requires":[3]`, `"session_checks":["go test ./..."]`, `"checks":["Open link"]`, "The selected link opens."} {
		if !strings.Contains(validation, part) {
			t.Fatal(validation)
		}
	}
	preview := c.run("plan-preview")
	for _, part := range []string{"Resize without moving focus.", "Keep navigation local.", "Distinguish links with the same target.", "Select the second link", "The selected link opens.", "Check the highlight and counter.", "Requires", "Open link"} {
		if !strings.Contains(preview, part) {
			t.Fatal(part)
		}
	}
	c.run("plan-approve", "--revision", "1")
	before = c.run("session-history", "--json")
	status := c.run("session-status", "--json")
	tasks := c.run("task-list", "--json")
	for _, action := range []string{"plan-import", "plan-validate"} {
		for _, tc := range []struct{ body, hint string }{{"", "blank"}, {" \t\r\n", "blank"}, {"\xff", "UTF-8"}, {"# Goal\n\x1b", "control"}, {plan + "\n## Task 5 Invalid\n### Requires\n- 9", "Requires"}, {plan + "\n### Criterion 1\nReused", "Criterion"}} {
			cmd := c.cmd(action, "--session-id", c.id, "--stdin", "--json")
			cmd.Stdin = strings.NewReader(tc.body)
			hint := tc.hint
			if action == "plan-import" && hint == "Requires" {
				hint = "task not found"
			}
			if action == "plan-import" && hint == "Criterion" {
				hint = "duplicate"
			}
			failure(t, cmd, hint)
		}
		mixed := c.cmd(action, "--session-id", c.id, "--stdin", "absent.md")
		mixed.Stdin = strings.NewReader(plan)
		if out, err := mixed.Output(); err == nil || mixed.ProcessState.ExitCode() != 2 || len(out) != 0 {
			t.Fatal(action, err, string(out))
		}
	}
	if c.run("session-history", "--json") != before || c.run("session-status", "--json") != status || c.run("task-list", "--json") != tasks {
		t.Fatal("failed input changed state")
	}
	var history rpc.History
	raw := c.run("session-history", "--commands", "--json")
	if err := json.Unmarshal([]byte(raw), &history); err != nil || strings.Contains(raw, "Reused") {
		t.Fatal(raw, err)
	}
	var rejected, client int
	for _, row := range history.Commands.Rows {
		if row.Outcome == "rejected" && strings.HasPrefix(row.Command, "plan-") {
			rejected++
			if row.Origin == "client" {
				client++
			}
		}
	}
	if rejected != 14 || client != 10 {
		t.Fatal(rejected, client)
	}
	if got := stream("plan-import", strings.Replace(plan, "Resize without moving focus.", "New proposal.", 1)); !strings.Contains(got, `"active_revision":1,"revision":2,"approval":"pending"`) {
		t.Fatal(got)
	}
	if active := c.context(); *active.Revision != 1 || *active.Approval != "approved" || active.Draft.Revision != 2 {
		t.Fatal(active)
	}
}

func TestPlanStdinLimit(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "")
	defer output(t, c.cmd("server-stop"))
	prefix := "# Goal\r\n## Task 3 Three\r\n\t"
	content := prefix + strings.Repeat("é", (1<<20-len(prefix))/2) + strings.Repeat("x", len(prefix)%2)
	if len(content) != 1048576 {
		t.Fatal(len(content))
	}
	if err := os.WriteFile(c.cmd("server-state").Dir+"/--stdin", []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"plan-validate", "plan-import"} {
		cmd := c.cmd(action, "--session-id", c.id, "--stdin")
		cmd.Stdin = strings.NewReader(content)
		if got := output(t, cmd); !strings.Contains(got, map[string]string{"plan-validate": "Ready for approval", "plan-import": "1\n"}[action]) {
			t.Fatal(got)
		}
		oversized := c.cmd(action, "--session-id", c.id, "--stdin")
		oversized.Stdin = strings.NewReader(content + "x")
		failure(t, oversized, "1 MiB")
	}
	if got := c.run("plan-validate", "--json"); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
}
