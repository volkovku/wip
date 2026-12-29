package main_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestDashboardSessionStage(t *testing.T) {
	t.Parallel()
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	defer run("server-stop")
	id := strings.TrimSpace(run("session-start", "--project-id", "a", "--issue", "Goal", "--branch", "main", "--working-tree", "/missing"))
	root := strings.TrimSuffix(strings.TrimSpace(run("server-start")), "/rpc") + "/dashboard/"
	change := func(args ...string) { run(append(args, "--session-id", id)...) }
	stage := func(color, label string, details ...string) {
		t.Helper()
		badge := `<span class="badge bg-` + color + `-lt">` + label + "</span>"
		for _, path := range []string{"", "session/" + id} {
			page := dashboardPage(t, root+path, 200, id)
			if !strings.Contains(page, badge) {
				t.Fatalf("%s: missing %s", path, badge)
			}
			if path != "" {
				for _, detail := range details {
					if !strings.Contains(page, detail) {
						t.Fatalf("overview: missing %q", detail)
					}
				}
			}
		}
	}
	stage("secondary", "Open", "No plan")
	path := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Task 1 One"), 0600); err != nil {
		t.Fatal(err)
	}
	change("plan-import", path)
	stage("orange", "Wait approve", "Plan 1 pending")
	change("plan-approve", "--revision", "1")
	stage("blue", "Active", "Plan 1 approved")
	change("plan-draft")
	stage("orange", "Wait approve", "Plan 1 approved", "Draft 2 pending")
	change("plan-reject", "--revision", "2", "--reason", "Clarify")
	stage("red", "Rejected", "Plan 1 approved", "Draft 2 rejected")
	change("session-pause", "--reason", "Waiting")
	stage("yellow", "Paused", "Draft 2 rejected")
	change("session-resume")
	stage("red", "Rejected")
	change("plan-discard", "--revision", "2")
	stage("blue", "Active", "Plan 1 approved")
	change("session-pause", "--reason", "Waiting")
	stage("yellow", "Paused")
	change("session-resume")
	stage("blue", "Active")
	change("task-done", "1")
	change("session-review", approvalReport)
	change("session-finish")
	stage("green", "Completed", "Plan 1 approved")
}

func TestQuestionSessionStage(t *testing.T) {
	c := newEditor(t, questionPlan)
	defer output(t, c.cmd("server-stop"))
	origin := c.answerOrigin()
	path := "/dashboard/session/" + c.id
	stage := func(color, label, revision string) {
		t.Helper()
		for _, url := range []string{origin + "/dashboard/", origin + path} {
			html := dashboardPage(t, url, 200, `class="badge bg-`+color+`-lt">`+label+`</span>`)
			if revision != "" && (!strings.Contains(html, `href="`+path+`/plan?revision=`+revision+`"`) || strings.Contains(html, "data-approval=") || strings.Contains(html, "data-work-time")) {
				t.Fatal(html)
			}
		}
	}
	stage("purple", "Wait answers", "1")
	c.run("session-pause", "--reason", "Pause")
	stage("yellow", "Paused", "")
	c.run("session-resume")
	if got := postAnswers(c.answerRequest(origin, "1", answerBody)); got != 204 {
		t.Fatal(got)
	}
	stage("blue", "Answers submitted", "1")
	c.stream("plan-import", questionPlan)
	stage("purple", "Wait answers", "2")
	c.stream("plan-import", "# Goal\n## Task 1 First")
	stage("orange", "Wait approve", "")
	c.run("plan-approve", "--revision", "3")
	stage("blue", "Active", "")
	c.stream("plan-import", questionPlan)
	stage("purple", "Wait answers", "4")
	c.run("plan-discard", "--revision", "4")
	stage("blue", "Active", "")
}

func TestQuestionPausedDraft(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 Save")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("session-pause", "--reason", "Choose scope")
	c.stream("plan-import", questionPlan)
	origin := c.answerOrigin()
	path := "/dashboard/session/" + c.id
	check := func(action, label string) {
		t.Helper()
		c.expectNext("session-resume", `"question_state":"`+action+`"`)
		if got := c.run("session-next"); strings.Contains(got, "Approve revision") || !strings.Contains(got, label) {
			t.Fatal(got)
		}
		for _, url := range []string{origin + "/dashboard/", origin + path} {
			html := dashboardPage(t, url, 200, `class="badge bg-yellow-lt">Paused</span>`, `href="`+path+`/plan?revision=2"`, label)
			if strings.Contains(html, "data-approval=") || strings.Contains(html, "data-work-time") {
				t.Fatal(html)
			}
		}
	}
	check("answer", "Answer questions")
	req := c.answerRequest(origin, "2", answerBody)
	req.Header.Set("X-Wip-Answers", fmt.Sprintf("%x", sha256.Sum256([]byte(c.id+" 2 1 pending "))))
	if got := postAnswers(req); got != 204 {
		t.Fatal(got)
	}
	check("revise", "Read answers")
	c.run("plan-discard", "--revision", "2")
	c.expectNext("session-resume")
	if got := c.run("session-next"); strings.Contains(got, "Draft") {
		t.Fatal(got)
	}
	for _, url := range []string{origin + "/dashboard/", origin + path} {
		if got := dashboardPage(t, url, 200, "Paused"); strings.Contains(got, "Read answers") || strings.Contains(got, "Answer questions") {
			t.Fatal(got)
		}
	}
}
