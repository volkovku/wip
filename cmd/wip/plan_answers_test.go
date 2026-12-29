package main_test

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

const answerBody = `{"answers":[{"question_id":7,"text":"  Custom ✓  "},{"question_id":1,"option_id":2}]}`
const answerList = `[{"question_id":1,"option_id":2,"label":"JSON file"},{"question_id":7,"text":"  Custom ✓  "}]`

func (c editorCLI) answerRequest(origin, revision, body string) *http.Request {
	c.t.Helper()
	target := origin + "/dashboard/session/" + c.id + "/plan/answers?revision=" + revision
	r, err := http.NewRequest(http.MethodPost, target, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	r.Header.Set("Origin", origin)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Wip-Answers", fmt.Sprintf("%x", sha256.Sum256([]byte(c.id+" "+revision+" 0 pending "))))
	return r
}

func postAnswers(r *http.Request) int {
	client := http.Client{Timeout: 5 * time.Second}
	response, err := client.Do(r)
	if err != nil {
		return 0
	}
	response.Body.Close()
	return response.StatusCode
}

func (c editorCLI) answerOrigin() string {
	return strings.TrimSuffix(strings.TrimSpace(output(c.t, c.cmd("server-start"))), "/rpc")
}

func TestAnswerSubmission(t *testing.T) {
	c := newEditor(t, questionPlan)
	defer output(t, c.cmd("server-stop"))
	origin := c.answerOrigin()
	before := c.run("session-history", "--json")
	for _, body := range []string{
		`{}`, `{"answers":[]}`, `{"answers":[{"question_id":1,"option_id":2}]}`,
		`{"answers":[{"question_id":1,"option_id":2},{"question_id":1,"option_id":2}]}`,
		`{"answers":[{"question_id":1,"option_id":3},{"question_id":7,"text":"yes"}]}`,
		`{"answers":[{"question_id":2,"option_id":1},{"question_id":7,"text":"yes"}]}`,
		`{"answers":[{"question_id":1,"option_id":1,"text":""},{"question_id":7,"text":"yes"}]}`,
		`{"answers":[{"question_id":1,"option_id":1,"label":"Lie"},{"question_id":7,"text":"yes"}]}`,
		`{"answers":[{"question_id":1,"option_id":1},{"question_id":7,"text":"  "}]}`,
		`{"answers":[{"question_id":1,"option_id":1},{"question_id":7,"text":"\ud800"}]}`,
		strings.Replace(answerBody, "Custom", "\xff", 1), strings.Replace(answerBody, "Custom", strings.Repeat("x", 2049), 1),
		strings.Replace(answerBody, "Custom", `\u0000`, 1), strings.Replace(answerBody, `"question_id":7`, `"question_id":7,"question_id":7`, 1),
		answerBody + "{}", answerBody + "\x00",
	} {
		if got := postAnswers(c.answerRequest(origin, "1", body)); got != 400 {
			t.Fatalf("invalid input returned %d for %.100q", got, body)
		}
	}
	for _, mutate := range []func(*http.Request){
		func(r *http.Request) { r.Header.Del("Origin") },
		func(r *http.Request) { r.Header.Set("Origin", "https://example.invalid") },
		func(r *http.Request) { r.Header.Del("X-Wip-Answers") },
		func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") },
		func(r *http.Request) { r.Header.Set("X-Wip-Translate", "ru") },
	} {
		req := c.answerRequest(origin, "1", answerBody)
		mutate(req)
		if got := postAnswers(req); got != 403 {
			t.Fatal(got)
		}
	}
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	atLimit := strings.Replace(answerBody, "  Custom ✓  ", strings.Repeat("é", 1024), 1)
	atLimit += strings.Repeat(" ", (64<<10)-len(atLimit))
	for _, streamed := range []bool{false, true} {
		req := c.answerRequest(origin, "1", atLimit+" ")
		if streamed {
			req.ContentLength = -1
		}
		if got := postAnswers(req); got != 413 {
			t.Fatal(got)
		}
	}
	req := c.answerRequest(origin, "1", atLimit)
	req.ContentLength = -1
	if got := postAnswers(req); got != 204 {
		t.Fatal(got)
	}
	if got := postAnswers(c.answerRequest(origin, "1", answerBody)); got != 409 {
		t.Fatal(got)
	}
	c.reject("question", "plan-approve", "--revision", "1")
}

func TestAnswerWaitRecovery(t *testing.T) {
	c := newEditor(t, questionPlan)
	defer output(t, c.cmd("server-stop"))
	origin := c.answerOrigin()
	page := origin + "/dashboard/session/" + c.id
	wait := startPlanWait(c, "1", "--answers")
	second := startPlanWait(c, "1", "--answers")
	normal := startPlanWait(c, "1")
	awaitWaiters(t, page, 3)
	other := editorCLI{t, c.cmd, strings.TrimSpace(output(t, c.cmd("session-start", "--project-id", "other", "--issue", "Other", "--working-tree", "/missing", "--branch", "demo")))}
	other.stream("plan-import", questionPlan)
	if got := postAnswers(other.answerRequest(origin, "1", answerBody)); got != 204 {
		t.Fatal(got)
	}
	for _, pending := range []*planWaiter{wait, second, normal} {
		select {
		case <-pending.first:
			t.Fatal("wrong session released a waiter")
		default:
		}
	}
	results := make(chan int, 2)
	for range 2 {
		go func() { results <- postAnswers(c.answerRequest(origin, "1", answerBody)) }()
	}
	a, b := <-results, <-results
	if min(a, b) != 204 || max(a, b) != 409 {
		t.Fatal(a, b)
	}
	want := `{"session_id":"` + c.id + `","revision":1,"decision":"answered","answers":` + answerList + "}\n"
	wait.expect(t, want, "")
	second.expect(t, want, "")
	normal.expect(t, "", "answered")
	c.expectNext("revise")
	if got := c.run("session-history", "--json"); strings.Count(got, `"kind":"plan-answered"`) != 1 || !strings.Contains(got, answerList) {
		t.Fatal(got)
	}
	if got := c.run("session-history", "--commands", "--json"); strings.Contains(got, "Custom") {
		t.Fatal(got)
	}
	if got := c.run("plan-show", "--revision", "1", "--json"); !strings.Contains(got, answerList) {
		t.Fatal(got)
	}
	c.stream("plan-import", questionPlan)
	c.expectNext("answer")
	c.run("session-export", "--json")
	if got := postAnswers(c.answerRequest(origin, "1", answerBody)); got != 409 {
		t.Fatal(got)
	}
	output(t, c.cmd("server-stop"))
	origin = c.answerOrigin()
	if got := c.run("plan-wait", "--revision", "1", "--answers", "--json"); got != want {
		t.Fatal(got)
	}
	if got := postAnswers(c.answerRequest(origin, "2", answerBody)); got != 204 {
		t.Fatal(got)
	}
	c.stream("plan-import", "# Settings\n## Task 1 Save")
	c.expectNext("approve")
	c.reject("question", "plan-wait", "--revision", "3", "--answers")
	c.run("plan-approve", "--revision", "3")
	c.expectNext("start")
}

func TestAnswerWaitCancellation(t *testing.T) {
	c := newEditor(t, questionPlan)
	defer output(t, c.cmd("server-stop"))
	page := c.answerOrigin() + "/dashboard/session/" + c.id
	wait := startPlanWait(c, "1", "--answers")
	awaitWaiters(t, page, 1)
	if err := wait.cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if got := <-wait.output; got != "" || wait.cmd.Wait() == nil {
		t.Fatal("interruption indicated submission")
	}
	awaitWaiters(t, page, 0)
	wait = startPlanWait(c, "1", "--answers")
	awaitWaiters(t, page, 1)
	c.run("plan-edit", "--goal", "Replaced")
	wait.expect(t, "", "superseded")
	wait = startPlanWait(c, "2", "--answers")
	awaitWaiters(t, page, 1)
	c.run("plan-reject", "--revision", "2", "--reason", "Clarify")
	wait.expect(t, "", "rejected")
}

func TestAnswerCompetingEditAndDeletion(t *testing.T) {
	c := newEditor(t, questionPlan)
	defer output(t, c.cmd("server-stop"))
	origin := c.answerOrigin()
	page := origin + "/dashboard/session/" + c.id
	req := c.answerRequest(origin, "1", answerBody)
	edit := c.cmd("plan-edit", "--session-id", c.id, "--goal", "New question round")
	if err := edit.Start(); err != nil {
		t.Fatal(err)
	}
	status := postAnswers(req)
	if err := edit.Wait(); err != nil {
		t.Fatal(err)
	}
	if status == 204 {
		if got := c.run("plan-wait", "--answers", "--revision", "1", "--json"); !strings.Contains(got, answerList) {
			t.Fatal(got)
		}
	} else if status == 409 {
		c.reject("superseded", "plan-wait", "--answers", "--revision", "1")
	} else {
		t.Fatal(status)
	}
	c.expectNext("answer")
	wait := startPlanWait(c, "2", "--answers")
	awaitWaiters(t, page, 1)
	target := page + "/delete"
	postDeletion(t, target, origin, deletionToken(t, dashboardPage(t, target, 200)), 303)
	wait.expect(t, "", "session not found")
}

func TestQuestionFormHistory(t *testing.T) {
	c := newEditor(t, questionPlan)
	defer output(t, c.cmd("server-stop"))
	origin := c.answerOrigin()
	plan := origin + "/dashboard/session/" + c.id + "/plan?revision="
	current := dashboardPage(t, plan+"latest", 200, "Submit answers", "Select recommended", "<fieldset", "<legend", "Where should settings live?", "Recommended", "Other", "data-revision=\"1\"")
	if strings.Contains(current, " checked") || strings.Contains(current, "Approve plan") || strings.Count(current, `type="radio"`) != 6 {
		t.Fatal(current)
	}
	if got := c.run("plan-preview"); strings.Contains(got, "<form") || strings.Contains(got, "Submit answers") {
		t.Fatal(got)
	}
	if got := postAnswers(c.answerRequest(origin, "1", strings.Replace(answerBody, "Custom", "<script>alert(1)</script> https://example.invalid", 1))); got != 204 {
		t.Fatal(got)
	}
	c.stream("plan-import", questionPlan)
	if got := dashboardPage(t, plan+"1", 200, "Answers submitted", "JSON file", "&lt;script&gt;alert(1)&lt;/script&gt;"); strings.Contains(got, "<form") || strings.Contains(got, "<script>alert(1)") || strings.Contains(got, "href=\"https://example.invalid") {
		t.Fatal(got)
	}
	dashboardPage(t, plan+"2", 200, "Submit answers")
	c.stream("plan-import", "# Settings\n## Task 1 Save")
	if got := dashboardPage(t, plan+"2", 200, "Where should settings live?"); strings.Contains(got, "<form") {
		t.Fatal(got)
	}
	dashboardPage(t, plan+"3", 200, "Approve plan")
}

func TestQuestionAnswerLimit(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 Save")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	before := c.run("session-history", "--json")
	const round = "# Goal\n## Question 1 Where?\n- Here\n- There\n## Task 1 Save\n"
	for _, action := range []string{"plan-validate", "plan-import"} {
		cmd := c.cmd(action, "--session-id", c.id, "--stdin")
		cmd.Stdin = strings.NewReader(round + strings.Repeat("&", 838000))
		failure(t, cmd, "8 MiB")
	}
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal("oversized round changed history")
	}
	body := round + strings.Repeat("&", 834000)
	c.stream("plan-validate", body)
	c.stream("plan-import", body)
	origin := c.answerOrigin()
	text := strings.Repeat("&", 2048)
	req := c.answerRequest(origin, "2", `{"answers":[{"question_id":1,"text":"`+text+`"}]}`)
	req.Header.Set("X-Wip-Answers", fmt.Sprintf("%x", sha256.Sum256([]byte(c.id+" 2 1 pending "))))
	if got := postAnswers(req); got != http.StatusNoContent {
		t.Fatal(got)
	}
	checkPreview := func(state string) {
		t.Helper()
		got := c.run("plan-preview", "--revision", "2", "--json")
		if !strings.Contains(got, `"approval":"`+state+`"`) || !strings.Contains(got, strings.Repeat(`\u0026amp;`, 2048)) || len(got)+71 > 8<<20 {
			t.Fatalf("preview for %s has length %d", state, len(got))
		}
	}
	checkPreview("pending")
	c.reject("8 MiB", "plan-reject", "--revision", "2", "--reason", strings.Repeat("&", 3000))
	checkPreview("pending")
	c.run("plan-reject", "--revision", "2", "--reason", "Clarify")
	checkPreview("rejected")
	c.run("plan-discard", "--revision", "2")
	checkPreview("discarded")
}
