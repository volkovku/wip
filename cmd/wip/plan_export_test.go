package main_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPlanViews(t *testing.T) {
	cmd, db := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	session := func() string {
		return strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	}
	id, other := session(), session()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer server.Close()
	path := cmd("server-state").Dir + "/plan.md"
	missing := path + ".missing"
	source := strings.Replace(linkPlan, "Select the second link, then resize the terminal.", "Select the second link, then resize the terminal."+fmt.Sprintf("\n[link](%s) ![image](%s)\n\n<script>alert(1)</script>\n\n```sh\n## Task 9 Fake\ntouch %s\n```", server.URL, server.URL, missing), 1)
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if got := run("plan-import", "--session-id", id, path); got != "1\n" {
		t.Fatal(got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	status := run("session-status", "--session-id", id, "--json")
	want := fmt.Sprintf("<!-- wip: revision 1, approval pending -->\n\n%s", source)
	for range 2 {
		for _, view := range []string{"export", "preview"} {
			args := []string{"plan-" + view, "--session-id", id}
			doc := run(args...)
			var result map[string]any
			field := "markdown"
			if view == "preview" {
				field = "html"
				for _, s := range []string{"<!doctype html>", "<meta charset=\"utf-8\">", "Revision 1", "pending", "Task 3 Preserve the selected link", "Requirement 1", "Requirement 2", "Criterion 1", "&lt;script&gt;alert(1)&lt;/script&gt;", server.URL, "## Task 9 Fake", "touch " + missing} {
					if !strings.Contains(doc, s) {
						t.Errorf("missing %q in %s", s, doc)
					}
				}
				for _, s := range []string{"<script", "<img", "<a ", "href=", "src=", "onclick="} {
					if strings.Contains(doc, s) {
						t.Errorf("active %q", s)
					}
				}
			} else if doc != want {
				t.Errorf("export %q, want %q", doc, want)
			}
			if err := json.Unmarshal([]byte(run(append(args, "--revision", "1", "--json")...)), &result); err != nil || len(result) != 5 || result[field] != doc || result["session_id"] != id || result["project_id"] != "ader" || result["revision"] != float64(1) || result["approval"] != "pending" {
				t.Fatalf("result %v: %v", result, err)
			}
			failure(t, cmd("plan-"+view, "--session-id", other), "no plan")
			failure(t, cmd("plan-"+view, "--session-id", id, "--revision", "2", "--json"), "revision not found")
			failure(t, cmd("plan-"+view, "--session-id", "00000000-0000-0000-0000-000000000001"), "session not found")
		}
		if got := run("session-status", "--session-id", id, "--json"); got != status {
			t.Fatal(got)
		}
		run("server-stop")
		run("server-start")
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM events WHERE session_id=?", id).Scan(&count); err != nil || count != 2 {
		t.Fatalf("events %d: %v", count, err)
	}
	if calls.Load() != 0 {
		t.Fatal("request made")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(want), 0600); err != nil {
		t.Fatal(err)
	}
	if got := run("plan-import", "--session-id", id, path); got != "2\n" {
		t.Fatal(got)
	}
	if got := run("plan-export", "--session-id", id); got != strings.Replace(want, "revision 1", "revision 2", 1) {
		t.Fatal(got)
	}
	run("server-stop")
}
