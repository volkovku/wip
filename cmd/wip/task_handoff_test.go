package main_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestTaskHandoffCLI(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "target", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/task.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Task 4 Four\n## Task 3 Three"), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "1")
	run("task-start", "3", "--session-id", id, "--actor", "Ada")
	const first = `{"reporter":"Ada","done":["old"],"remaining":[],"decisions":[],"uncertainties":[]}`
	run("task-handoff", "3", first, "--session-id", id)
	if got := run("session-next", "--session-id", id); !strings.Contains(got, "Continue #3") {
		t.Fatal(got)
	}
	run("task-block", "3", "--session-id", id, "--reason", "Wait")
	var accesses atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { accesses.Add(1) }))
	defer target.Close()
	marker := cmd("server-state").Dir + "/marker"
	report := rpc.Handoff{Reporter: "Bo", Done: []string{"one", "two"}, Remaining: []string{"touch " + marker}, Decisions: []string{"<script>alert(1)</script>"}, Uncertainties: []string{target.URL, "/missing/worktree"}}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	stdin := func(value string) string {
		c := cmd("task-handoff", "3", "-", "--session-id", id, "--json")
		c.Stdin = strings.NewReader(value)
		return output(t, c)
	}
	if got := stdin(string(raw)); !strings.Contains(got, `"version":8`) {
		t.Fatal(got)
	}
	for _, bad := range []string{first + " {}", first + "\xff", first + strings.Repeat(" ", 8<<20), strings.Replace(first, "old", strings.Repeat("<", 1400000), 1)} {
		c := cmd("task-handoff", "3", "-", "--session-id", id)
		c.Stdin = strings.NewReader(bad)
		if out, err := c.Output(); err == nil || len(out) != 0 {
			t.Fatal(err, len(out))
		}
	}
	run("step-finish", "1", "--session-id", id, "--outcome", "interrupted")
	run("server-stop")
	endpoint := strings.TrimSpace(run("server-start"))
	dashboardPage(t, strings.TrimSuffix(endpoint, "/rpc")+"/dashboard/session/"+id, 200, "Latest handoff · Bo", "&lt;script&gt;alert(1)&lt;/script&gt;", target.URL)
	for _, flags := range [][]string{nil, {"--json"}} {
		got := run(append([]string{"task-show", "3", "--session-id", id}, flags...)...)
		if strings.Contains(got, "old") || !strings.Contains(got, target.URL) || !strings.Contains(got, "Wait") || !strings.Contains(got, "touch "+marker) {
			t.Fatal(got)
		}
	}
	run("task-unblock", "3", "--session-id", id)
	for _, flags := range [][]string{nil, {"--json"}} {
		got := run(append([]string{"session-history", "3", "--session-id", id}, flags...)...)
		if !strings.Contains(got, id) || !strings.Contains(got, "interrupted") || !strings.Contains(got, "Wait") || !strings.Contains(got, target.URL) || !strings.Contains(got, "old") || strings.Index(got, "old") >= strings.Index(got, target.URL) {
			t.Fatal(got)
		}
	}
	if got := run("session-history", "--session-id", id, "--json"); !strings.Contains(got, "plan-approved") || !strings.Contains(got, "task-handoff") {
		t.Fatal(got)
	}
	for _, scope := range [][]string{{"3"}, nil} {
		args := append([]string{"session-history", "--session-id", id, "--commands"}, scope...)
		for _, flags := range [][]string{nil, {"--json"}} {
			params := append(args, flags...)
			first, second := run(params...), run(params...)
			if strings.Contains(second, "touch "+marker) || strings.Contains(second, target.URL) || strings.Contains(second, "Wait") || !strings.Contains(second, "task-handoff") || !strings.Contains(second, "session-history") {
				t.Fatal(second)
			}
			if len(flags) > 0 {
				var a, b rpc.History
				if json.Unmarshal([]byte(first), &a) != nil || json.Unmarshal([]byte(second), &b) != nil || a.Commands == nil || b.Commands == nil || b.Commands.Work.ResponseBytes != a.Commands.Work.ResponseBytes || b.Commands.Other.Count != a.Commands.Other.Count+1 || len(b.Commands.Rows) != len(a.Commands.Rows)+1 {
					t.Fatal(first, second)
				}
			}
		}
	}
	dashboardPage(t, strings.TrimSuffix(endpoint, "/rpc")+"/dashboard/session/"+id+"/activity?view=commands&task=3", 200, "task-handoff", "session-history", "Retrospective", "Work")
	if got := run("session-next", "--session-id", id); !strings.Contains(got, "Resume #3") {
		t.Fatal(got)
	}
	if got := run("task-start", "3", "--session-id", id, "--actor", "Bo"); got != "2\n" {
		t.Fatal(got)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) || accesses.Load() != 0 {
		t.Fatal(err, accesses.Load())
	}
	run("server-stop")
}
