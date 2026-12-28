package main_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTaskDoneCLI(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Task 3 Three\n## Task 4 Four"), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "1")
	run("task-start", "3", "--session-id", id, "--actor", "Ada")
	if got := run("task-done", "3", "--session-id", id, "--actor", "Ada", "--if-version", "5"); got != "Task #3 completed · version 7\n" {
		t.Fatal(got)
	}
	if got := run("session-history", "3", "--session-id", id); !strings.Contains(got, "task-completed") || !strings.Contains(got, "step-finished") {
		t.Fatal(got)
	}
	run("server-stop")
}

func TestTaskDoneWorkflow(t *testing.T) {
	for _, early := range []bool{false, true} {
		name := "verify after closure"
		if early {
			name = "verify before closure"
		}
		t.Run(name, func(t *testing.T) {
			cmd, _ := sessionServer(t)
			run := func(args ...string) string { return output(t, cmd(args...)) }
			home := cmd("server-state").Dir
			id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", home+"/missing"))
			path := home + "/plan.md"
			if err := os.WriteFile(path, []byte(linkPlan), 0600); err != nil {
				t.Fatal(err)
			}
			run("plan-import", path, "--session-id", id)
			run("plan-approve", "--session-id", id, "--revision", "1")
			run("task-start", "3", "--session-id", id, "--actor", "Ada")
			failure(t, cmd("task-done", "3", "--session-id", id), "criterion_id 1 is missing")
			var requests atomic.Int64
			trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1) }))
			defer trap.Close()
			marker := home + "/marker"
			report := strings.NewReplacer("failed", "passed", "go test ./...", "touch "+marker, "https://example.invalid/run/42", trap.URL).Replace(failedCheck)
			criterion := strings.TrimSuffix(report, "}") + `,"criterion_id":1}`
			run("task-check", "3", criterion, "--session-id", id)
			failure(t, cmd("task-done", "3", "--session-id", id, "--json"), "Check the highlight and counter.")
			sessionReport := strings.Replace(report, "Check the highlight and counter.", "go test ./...", 1)
			if early {
				run("session-verify", sessionReport, "--session-id", id)
			}
			run("task-check", "3", report, "--session-id", id)
			result := run("task-done", "3", "--session-id", id, "--actor", "Ben", "--json")
			for _, field := range []string{id, `"project_id":"ader"`, `"task_id":3`, `"revision":1`, `"version":`} {
				if !strings.Contains(result, field) {
					t.Fatal(result)
				}
			}
			failure(t, cmd("task-done", "3", "--session-id", id, "--json"), "closed")
			stage := "verify"
			if early {
				stage = "review"
			}
			inspect := func() []string {
				t.Helper()
				endpoint := strings.TrimSpace(run("server-start"))
				url := strings.TrimSuffix(endpoint, "/rpc") + "/dashboard/session/" + id
				dashboardPage(t, url, 200, "1 of 1 complete", "Closed")
				page := dashboardPage(t, url+"/activity", 200, "Task completed", "Step finished", "Ben", "Criterion #1 · Check the highlight and counter.", trap.URL)
				dashboardPage(t, url+"/activity?view=commands&task=3", 200, "task-done", "rejected", "succeeded")
				show := run("task-show", "3", "--session-id", id, "--json")
				list := run("task-list", "--session-id", id, "--json")
				status := run("session-status", "--session-id", id, "--json")
				next := run("session-next", "--session-id", id, "--json")
				history := run("session-history", "3", "--session-id", id, "--json")
				log := run("session-history", "3", "--session-id", id, "--commands", "--json")
				for result, part := range map[string]string{show: `"claim":null`, list: `"status":"closed"`, status: `"stage":"` + stage + `"`, next: `"action":"` + stage + `"`, history: `"kind":"task-completed"`, log: `"task-done":4`} {
					if !strings.Contains(result, part) {
						t.Fatal(result)
					}
				}
				if !strings.Contains(status, `"state":"open"`) || !strings.Contains(status, `"completed":1,"total":1`) || !strings.Contains(show, `"criterion_id":1`) || !strings.Contains(history, trap.URL) || strings.Contains(log, trap.URL) {
					t.Fatal(status, show, history, log)
				}
				return []string{show, list, status, next, history, page}
			}
			before := inspect()
			run("server-stop")
			after := inspect()
			for i, view := range before {
				if view != after[i] {
					t.Fatalf("restart changed view %d", i)
				}
			}
			if !early {
				run("session-verify", sessionReport, "--session-id", id)
				if got := run("session-next", "--session-id", id, "--json"); !strings.Contains(got, `"action":"review"`) {
					t.Fatal(got)
				}
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) || requests.Load() != 0 {
				t.Fatal(err, requests.Load())
			}
			run("server-stop")
		})
	}
}
