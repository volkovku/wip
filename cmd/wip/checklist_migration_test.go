package main_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestChecklistMigration(t *testing.T) {
	var requests atomic.Int64
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1) }))
	defer trap.Close()
	for _, heading := range []string{"Implementation", "Ordered implementation"} {
		t.Run(heading, func(t *testing.T) {
			source := "# Goal\n## Shared constraints\n- Stay local\n## Mockup\n```text\n- [x] Example\n```\n## Acceptance criteria\n- Task 2: Visible\n- Unknown owner\n## Required checks\n- suite\n## " + heading + "\n- [x] First\n  - Record work\n- [ ] Second\n  - Keep details\n  - Check: focused\n\n## Checkpoint\napproved, passed, reviewed\nUnknown note " + trap.URL
			c := newEditor(t, source)
			defer output(t, c.cmd("server-stop"))
			path := c.cmd("server-state").Dir + "/input.md"
			if bytes, err := os.ReadFile(path); err != nil || string(bytes) != source {
				t.Fatal(err, string(bytes))
			}
			c.reject("explicit IDs", "plan-import", path)
			if got := c.run("task-list"); !strings.Contains(got, "closed") || !strings.Contains(got, "Second") || strings.Contains(got, "Example") {
				t.Fatal(got)
			}
			for _, part := range []string{"Unmapped criteria", "Unknown owner", "Unknown note " + trap.URL, "- [x] Example", "Closed by import"} {
				if got := c.run("plan-preview"); !strings.Contains(got, part) {
					t.Fatal(got)
				}
			}
			show := c.run("task-show", "2", "--json")
			for _, part := range []string{"Keep details", "Stay local", `"criteria":[{"id":1,"text":"Visible"}]`, `"session_checks":"- suite"`, `"checks":"- focused"`} {
				if !strings.Contains(show, part) {
					t.Fatal(show)
				}
			}
			before := c.run("session-history", "--json")
			c.reject("unmapped criteria", "plan-approve", "--revision", "1")
			if got := c.run("session-history", "--json"); got != before {
				t.Fatal(got)
			}
			doc := c.run("plan-export")
			doc = strings.Replace(doc, "\n## Unmapped criteria\n- Unknown owner\n", "", 1) + "\n### Criterion 2\nUnknown owner\n"
			resolved := path + ".native"
			if err := os.WriteFile(resolved, []byte(doc), 0600); err != nil {
				t.Fatal(err)
			}
			c.run("plan-import", resolved)
			c.run("plan-approve", "--revision", "2")
			if got := c.run("plan-export"); !strings.Contains(got, "Unknown note "+trap.URL) || strings.Contains(got, "Unmapped criteria") {
				t.Fatal(got)
			}
			c.reject("missing", "task-done", "2")
			report := strings.NewReplacer("failed", "passed", "Check the highlight and counter.", "focused", `"revision":1`, `"revision":2`).Replace(failedCheck)
			c.run("task-check", "2", report)
			for _, id := range []string{"1", "2"} {
				c.run("task-check", "2", strings.TrimSuffix(report, "}")+`,"criterion_id":`+id+"}")
			}
			c.run("task-done", "2")
			c.reject("pending", "session-review", reopenedApproval)
			c.run("session-verify", strings.Replace(report, "focused", "suite", 1))
			c.run("session-review", reopenedApproval)
		})
	}
	if requests.Load() != 0 {
		t.Fatal(requests.Load())
	}
}

func TestIndentedLegacyEvidence(t *testing.T) {
	const source = "# Goal\n## Implementation\n- [ ] Launch\n    - Criterion: launch\n    - Check: go test ./...\n    ```text\n    - [x] Example\n    - Criterion: fake\n    - Check: fake\n    ```"
	c := newEditor(t, source)
	defer output(t, c.cmd("server-stop"))
	show := c.run("task-show", "1", "--json")
	for _, part := range []string{`"criteria":[{"id":1,"text":"launch"}]`, `"checks":"- go test ./..."`, "- [x] Example", "- Criterion: fake", "- Check: fake"} {
		if !strings.Contains(show, part) {
			t.Fatal(show)
		}
	}
	c.run("plan-approve", "--revision", "1")
	c.reject("criterion_id 1 is missing", "task-done", "1")
	report := strings.Replace(failedCheck, "failed", "passed", 1)
	c.run("task-check", "1", strings.TrimSuffix(report, "}")+`,"criterion_id":1}`)
	c.reject("go test ./...", "task-done", "1")
}
