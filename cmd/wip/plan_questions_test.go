package main_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

const questionPlan = `# Settings
Choose storage before migrating.

## Question 1 Where should settings live?
- [recommended] SQLite
- JSON file

## Question 7 Move existing data?
- Yes
- No
`

func (c editorCLI) stream(action, body string) string {
	c.t.Helper()
	cmd := c.cmd(action, "--session-id", c.id, "--stdin", "--json")
	cmd.Stdin = strings.NewReader(body)
	return output(c.t, cmd)
}

func TestQuestionImport(t *testing.T) {
	c := newEditor(t, "")
	defer output(t, c.cmd("server-stop"))
	check := func(validation string) {
		t.Helper()
		for _, part := range []string{`"status":"questions"`, `"tasks":[]`, `"id":1,"prompt":"Where should settings live?"`, `"id":1,"label":"SQLite"},{"id":2,"label":"JSON file"}],"recommended":1`, `"id":7,"prompt":"Move existing data?"`, `"id":1,"label":"Yes"},{"id":2,"label":"No"}`} {
			if !strings.Contains(validation, part) || strings.Count(validation, "recommended") != 1 {
				t.Fatal(validation)
			}
		}
	}
	before := c.run("session-history", "--json")
	check(c.stream("plan-validate", questionPlan))
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	c.stream("plan-import", questionPlan)
	check(c.run("plan-validate", "--json"))
	c.expectNext("answer")
	if got := c.run("session-context", "--json"); !strings.Contains(got, `"action":"answer","actor":"owner"`) {
		t.Fatal(got)
	}
	if got := c.run("plan-preview"); !strings.Contains(got, "SQLite") || !strings.Contains(got, "JSON file") || strings.Contains(got, "Submit answers") {
		t.Fatal(got)
	}
	origin := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc")
	plan := origin + "/dashboard/session/" + c.id + "/plan"
	if got := dashboardPage(t, plan+"?revision=1", 200, "Where should settings live?"); strings.Contains(got, "Approve plan") {
		t.Fatal(got)
	}
	tag := fmt.Sprintf("%x", sha256.Sum256([]byte(c.id+" 1 0 pending ")))
	approveDashboard(t, plan+"/approve?revision=1", origin, tag, 422)
	c.reject("question", "plan-approve", "--revision", "1")
	path := c.cmd("server-state").Dir + "/questions.md"
	if err := os.WriteFile(path, []byte(c.run("plan-export")), 0600); err != nil {
		t.Fatal(err)
	}
	check(c.run("plan-validate", path, "--json"))
	c.run("plan-import", path)
	c.run("plan-edit", "--goal", "New goal")
	check(c.run("plan-validate", "--json"))
	c.stream("plan-import", questionPlan+"\n## Task 1 Store settings")
	c.reject("approval", "task-start", "1")
	c.run("plan-reject", "--revision", "4", "--reason", "Clarify")
	c.expectNext("correct")
	c.stream("plan-import", "# Settings\n## Task 1 Save")
	c.expectNext("approve")
	c.run("plan-approve", "--revision", "5")
	c.expectNext("start")
}

func TestQuestionInvalid(t *testing.T) {
	c := newEditor(t, questionPlan)
	defer output(t, c.cmd("server-stop"))
	before := c.run("session-history", "--json")
	for _, body := range []string{
		"## Question 1\n- A\n- B", "## Question 1 Choose\n- A\n- ", "## Question 1 Choose\n- A", "## Question 1 Choose\n- [recommended] A\n- [recommended] B",
		"## Question 1 Choose\n- A\n- B\n## Question 1 Again?\n- A\n- B", "## Task 1 Save\n## Question 1 Choose\n- A\n- B",
		"## Question 1 Choose\n- A\n- B\ncontinuation", "### Question 1 Choose\n- A\n- B", "## Question 1 Choose\n- A\n- [recommended]",
		"## Question 1 " + strings.Repeat("x", 1025) + "\n- A\n- B", "## Question 1 Choose\n- A\n- " + strings.Repeat("x", 513),
		"## Question 1 Choose\n" + strings.Repeat("- A\n", 11),
	} {
		for _, action := range []string{"plan-import", "plan-validate"} {
			cmd := c.cmd(action, "--session-id", c.id, "--stdin")
			cmd.Stdin = strings.NewReader("# Goal\n" + body)
			if err := cmd.Run(); err == nil {
				t.Fatalf("%s accepted %q", action, body)
			}
		}
	}
	if c.run("session-history", "--json") != before {
		t.Fatal("invalid import changed history")
	}
	atLimit := questionPlan + strings.Repeat(" ", (1<<20)-len(questionPlan))
	c.stream("plan-import", atLimit)
	cmd := c.cmd("plan-import", "--session-id", c.id, "--stdin")
	cmd.Stdin = strings.NewReader(atLimit + " ")
	failure(t, cmd, "1 MiB")
}

func TestQuestionDraft(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First\n## Task 2 Second\n### Requires\n- 1")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	tasks := c.run("task-list", "--json")
	c.stream("plan-import", questionPlan)
	c.reject("question", "plan-approve", "--revision", "2")
	c.expectNext("answer")
	if got := c.run("session-context", "--json"); !strings.Contains(got, `"completed":1,"total":2`) || !strings.Contains(got, `"revision":1,"approval":"approved"`) || !strings.Contains(got, `"draft":{"revision":2`) {
		t.Fatal(got)
	}
	c.run("plan-reject", "--revision", "2", "--reason", "Clarify")
	c.run("plan-discard", "--revision", "2")
	if c.run("task-list", "--json") != tasks {
		t.Fatal("draft changed work")
	}
	c.expectNext("start")
}

func TestQuestionLegacy(t *testing.T) {
	c := newEditor(t, "")
	defer output(t, c.cmd("server-stop"))
	before := c.run("session-history", "--json")
	const question = "## Question 1 Where?\n- Here\n- There\n"
	for _, title := range []string{"Implementation", "Ordered implementation"} {
		checklist := "## " + title + "\n- [ ] First\n"
		for _, mixed := range []string{question + checklist, checklist + question} {
			for _, action := range []string{"plan-validate", "plan-import"} {
				cmd := c.cmd(action, "--session-id", c.id, "--stdin")
				cmd.Stdin = strings.NewReader("# Goal\n" + mixed)
				if err := cmd.Run(); err == nil {
					t.Fatalf("%s accepted a question in %s", action, title)
				}
			}
		}
	}
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	c.stream("plan-import", "# Goal\n## Implementation\n- [ ] First\n## Examples\n```\n"+question+"```")
	c.expectNext("approve", `"revision":1`)
}

func TestQuestionTaskHistory(t *testing.T) {
	c := newEditor(t, "# Goal\n## Implementation\n- [x] Existing")
	defer output(t, c.cmd("server-stop"))
	const task = "# Goal\n## Task 1 Existing"
	const provenance = "Closed by import from a legacy checkbox without check reports."
	c.stream("plan-import", questionPlan)
	req := c.answerRequest(c.answerOrigin(), "2", answerBody)
	if got := postAnswers(req); got != 204 {
		t.Fatal(got)
	}
	c.stream("plan-import", task)
	if got := c.run("task-list"); got != "#1 closed Existing\n" {
		t.Fatal(got)
	}
	if got := c.run("plan-export"); !strings.Contains(got, provenance) {
		t.Fatal(got)
	}
	c.stream("plan-import", questionPlan)
	c.stream("plan-import", task+"\n### Criterion 1\nVisible\n### Checks\n- Test")
	if got := c.run("task-list"); got != "#1 open Existing\n" {
		t.Fatal(got)
	}
	if got := c.run("plan-export"); !strings.Contains(got, provenance) {
		t.Fatal(got)
	}
	if got := c.run("session-history", "--json"); strings.Count(got, `"kind":"task-reopened"`) != 1 {
		t.Fatal(got)
	}
}

func TestQuestionExampleHistory(t *testing.T) {
	const plan = "# Goal\n## Task 1 Existing\n### Examples\nKeep this"
	c := newEditor(t, plan)
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.stream("plan-import", questionPlan)
	c.stream("plan-import", plan)
	if got := c.run("example-list", "1"); got != "#1 Keep this\n" {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "3")
	if got := c.run("task-list"); got != "#1 closed Existing\n" {
		t.Fatal(got)
	}
	c.run("example-edit", "1", "Updated")
	c.stream("plan-import", questionPlan)
	c.stream("plan-import", strings.Replace(plan, "Keep this", "Updated", 1)+"\n### Criterion 1\nVisible")
	if got := c.run("example-list", "1"); got != "#1 Updated\n" {
		t.Fatal(got)
	}
	if got := c.run("task-list"); got != "#1 closed Existing\n" {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "6")
	if got := c.run("task-list"); got != "#1 open Existing\n" {
		t.Fatal(got)
	}
}

func TestQuestionHiddenTasks(t *testing.T) {
	const plan = "# Goal\n## Task 1 Existing"
	c := newEditor(t, plan)
	defer output(t, c.cmd("server-stop"))
	c.stream("plan-validate", questionPlan)
	c.stream("plan-import", questionPlan)
	if got := c.run("task-list"); got != "" {
		t.Fatal(got)
	}
	c.reject("task not found", "task-show", "1")
	before := c.run("session-history", "--json")
	status := c.run("session-status", "--json")
	for _, action := range []string{"step-start", "comment-add", "decision-add"} {
		c.reject("task not found", action, "Research", "--task-id", "1")
	}
	c.reject("task not found", "task-start", "1")
	c.reject("task not found", "task-block", "1", "--reason", "Research")
	c.stream("plan-validate", plan)
	if c.run("session-history", "--json") != before || c.run("session-status", "--json") != status {
		t.Fatal("hidden task writes or validation changed activity or work time")
	}
	c.run("step-start", "Whole session")
	c.run("step-finish", "1", "--outcome", "succeeded")
	c.stream("plan-import", plan)
	c.run("plan-approve", "--revision", "3")
	c.stream("plan-import", questionPlan)
	c.run("plan-validate", "--json")
	for _, action := range []string{"step-start", "comment-add", "decision-add"} {
		c.run(action, "Research", "--task-id", "1")
	}
	c.run("step-finish", "2", "--outcome", "succeeded")
	c.run("plan-discard", "--revision", "4")
	c.expectNext("start")
}
