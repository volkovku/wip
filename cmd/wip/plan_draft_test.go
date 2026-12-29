package main_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestPlanDraftLegacyClosure(t *testing.T) {
	c := newEditor(t, "# Goal\n## Implementation\n- [x] First\n- [ ] Second")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	const note = "Closed by import from a legacy checkbox without check reports."
	verify := func() string {
		t.Helper()
		md := c.run("plan-export")
		if !strings.Contains(md, "## Task 1 First\n<!-- "+note+" -->") || strings.Count(md, note) != 1 {
			t.Fatal(md)
		}
		if got := c.run("plan-preview"); strings.Count(got, note) != 1 {
			t.Fatal(got)
		}
		if got := c.run("task-list"); got != "#1 closed First\n#2 open Second\n" {
			t.Fatal(got)
		}
		return md
	}
	md := verify()
	path := c.cmd("server-state").Dir + "/export.md"
	if err := os.WriteFile(path, []byte(md), 0600); err != nil {
		t.Fatal(err)
	}
	c.run("plan-draft")
	c.run("plan-import", path)
	verify()
	c.run("plan-approve", "--revision", "3")
	verify()
}

func TestPlanDraftLargeApproval(t *testing.T) {
	var doc strings.Builder
	doc.WriteString("# Goal\n")
	for i := 1; i <= 1000; i++ {
		fmt.Fprintf(&doc, "## Task %d T\n", i)
	}
	c := newEditor(t, doc.String())
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("plan-draft")
	if got := c.run("plan-approve", "--revision", "2"); got != "2 approved\n" {
		t.Fatal(got)
	}
	if got := c.run("session-status", "--json"); !strings.Contains(got, `"completed":1,"total":1000`) {
		t.Fatal(got)
	}
}

func TestPlanDraftRecovery(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First\n## Task 2 Second")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("plan-draft")
	c.run("task-edit", "2", "--summary", "Updated")
	output(t, c.cmd("server-stop"))
	base := strings.TrimSpace(output(t, c.cmd("server-start")))
	url := strings.TrimSuffix(base, "/rpc") + "/dashboard/session/" + c.id
	for _, cmd := range []string{"session-next", "session-status"} {
		if got := c.run(cmd); !strings.Contains(got, "1/2") || !strings.Contains(got, "Active revision 1") || !strings.Contains(got, "Draft revision 3 pending") {
			t.Fatal(got)
		}
	}
	dashboardPage(t, url, 200, "1 of 2 complete", "Plan 1 approved", "Draft 3 pending", "Second")
	preview := c.run("plan-preview")
	if !strings.Contains(preview, "Active revision 1") || !strings.Contains(preview, "Revision 3 · Approval pending") || !strings.Contains(preview, "Updated") {
		t.Fatal(preview)
	}
	if got := dashboardPage(t, url+"/plan?revision=latest", 200); previewContent(t, originalPreview(t, got)) != previewContent(t, preview) {
		t.Fatal(got)
	}
	if got := c.run("plan-export"); !strings.Contains(got, "revision 3, approval pending, active revision 1") || !strings.Contains(got, "Updated") {
		t.Fatal(got)
	}
	c.run("plan-reject", "--revision", "3", "--reason", "Clarify <scope>")
	dashboardPage(t, url, 200, "1 of 2 complete", "Plan 1 approved", "Draft 3 rejected", "Clarify &lt;scope&gt;")
	c.run("plan-discard", "--revision", "3")
	if got := dashboardPage(t, url, 200, "1 of 2 complete", "Plan 1 approved"); strings.Contains(got, "Draft 3 rejected") {
		t.Fatal(got)
	}
}

func TestPlanDraftFinalReview(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("session-review", approvalReport)
	c.run("plan-draft")
	if got := c.run("session-next", "--json"); !strings.Contains(got, `"action":"draft-decision"`) {
		t.Fatal(got)
	}
	c.run("session-review", changesReport)
	if got := c.run("session-next", "--json"); !strings.Contains(got, `"action":"correct"`) || !strings.Contains(got, `"revision":1`) || !strings.Contains(got, `"draft":{"revision":2`) {
		t.Fatal(got)
	}
	c.reject("discard", "session-finish")
	c.run("plan-discard", "--revision", "2")
	c.reject("pending", "session-finish")
}

func TestPlanDraftPreventsFinish(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("session-review", approvalReport)
	c.run("plan-draft")
	if got := c.run("session-next", "--json"); !strings.Contains(got, `"action":"draft-decision"`) {
		t.Fatal(got)
	}
	c.reject("discard", "session-finish")
	c.run("plan-discard", "--revision", "2")
	if got := c.run("session-next", "--json"); !strings.Contains(got, `"action":"session-finish"`) {
		t.Fatal(got)
	}
	c.run("session-finish")
}

func TestPlanDraftActivation(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First\n## Task 2 Second\n## Task 3 Third")
	defer output(t, c.cmd("server-stop"))
	c.reject("approval", "plan-draft")
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("criterion-add", "1", "Visible")
	path := c.cmd("server-state").Dir + "/replacement.md"
	save := func(doc string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(doc), 0600); err != nil {
			t.Fatal(err)
		}
	}
	save("# Goal\n## Task 2 Second\n## Task 1 First\n### Criterion 1\nVisible")
	c.run("plan-import", path)
	c.reject("superseded", "plan-approve", "--revision", "2")
	c.reject("superseded", "plan-discard", "--revision", "2")
	c.run("task-done", "2")
	c.run("task-start", "3")
	before := c.run("task-list", "--json")
	c.reject("active", "plan-approve", "--revision", "3")
	if c.run("task-list", "--json") != before || !strings.Contains(before, `"status":"closed"`) {
		t.Fatal(before)
	}
	c.run("step-finish", "1", "--outcome", "succeeded")
	c.run("plan-approve", "--revision", "3")
	c.reject("superseded", "plan-reject", "--revision", "3", "--reason", "Stale")
	if got := c.run("task-list"); got != "#2 closed Second\n#1 open First\n" {
		t.Fatal(got)
	}
	c.reject("retired", "plan-import", c.cmd("server-state").Dir+"/input.md")
	if got := c.run("session-history", "--json"); strings.Count(got, "task-reopened") != 1 {
		t.Fatal(got)
	}
}

func TestPlanDraftDiscard(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First\n## Task 2 Second")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-add", "--summary", "Third")
	if got := c.run("task-add", "--summary", "Fourth"); got != "4\n" {
		t.Fatal(got)
	}
	c.run("dependency-add", "1", "--requires", "4")
	c.run("plan-reject", "--revision", "4", "--reason", "Unneeded")
	if got := c.run("plan-discard", "--revision", "4"); got != "4 discarded\n" {
		t.Fatal(got)
	}
	c.reject("superseded", "plan-approve", "--revision", "4")
	c.reject("superseded", "plan-discard", "--revision", "4")
	if got := c.run("plan-export"); strings.Contains(got, "Fourth") || !strings.Contains(got, "revision 1, approval approved") {
		t.Fatal(got)
	}
	if got := c.run("plan-export", "--revision", "4"); !strings.Contains(got, "discarded") || !strings.Contains(got, "Fourth") {
		t.Fatal(got)
	}
	if got := c.run("task-add", "--summary", "Fifth"); got != "5\n" {
		t.Fatal(got)
	}
	if got := c.run("plan-export"); strings.Contains(got, "Requires") || !strings.Contains(got, "revision 5, approval pending") {
		t.Fatal(got)
	}
	if got := c.run("session-history", "--json"); !strings.Contains(got, "plan-discarded") || !strings.Contains(got, "Unneeded") {
		t.Fatal(got)
	}
}

func TestPlanDraftCompetingDecisions(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("criterion-add", "1", "Visible")
	approve := c.cmd("plan-approve", "--revision", "2", "--session-id", c.id)
	discard := c.cmd("plan-discard", "--revision", "2", "--session-id", c.id)
	if err := approve.Start(); err != nil {
		t.Fatal(err)
	}
	if err := discard.Start(); err != nil {
		t.Fatal(err)
	}
	approved, discarded := approve.Wait() == nil, discard.Wait() == nil
	if approved == discarded {
		t.Fatal("expected exactly one decision")
	}
	want := "#1 closed First\n"
	if approved {
		want = "#1 open First\n"
	}
	if got := c.run("task-list"); got != want {
		t.Fatal(got)
	}
}

func TestPlanDraftRejection(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First\n## Task 2 Second\n### Requires\n- 1")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("task-start", "2", "--actor", "Ada")
	first := c.run("task-show", "1", "--json")
	second := c.run("task-show", "2", "--json")
	if !strings.Contains(first, `"status":"closed"`) || !strings.Contains(second, `"status":"active"`) {
		t.Fatal(first, second)
	}
	second, live := taskWithoutWork(t, second)
	if live.RunningSince == "" {
		t.Fatal("missing live claim clock")
	}
	var held rpc.WorkTime
	if got := c.run("plan-draft"); got != "2 pending\n" {
		t.Fatal(got)
	}
	c.run("criterion-add", "1", "Visible")
	check := func(state string) {
		t.Helper()
		if got := c.run("session-status", "--json"); !strings.Contains(got, `"completed":1,"total":2`) ||
			!strings.Contains(got, `"revision":1,"approval":"approved"`) ||
			!strings.Contains(got, `"draft":{"revision":3,"approval":"`+state+`"`) {
			t.Fatal(got)
		}
		after, work := taskWithoutWork(t, c.run("task-show", "2", "--json"))
		if c.run("task-show", "1", "--json") != first || after != second {
			t.Fatal("draft changed task details, versions or claims")
		}
		if work.RunningSince != "" || work.ElapsedUS < live.ElapsedUS || held != (rpc.WorkTime{}) && held != work {
			t.Fatal(work)
		}
		held = work
	}
	check("pending")
	c.run("plan-reject", "--revision", "3", "--reason", "Clarify visibility")
	check("rejected")
	if got := c.run("plan-preview"); !strings.Contains(got, "Clarify visibility") || !strings.Contains(got, "Visible") {
		t.Fatal(got)
	}
	if got := c.run("session-history", "--json"); !strings.Contains(got, "plan-rejected") || strings.Contains(got, "task-reopened") {
		t.Fatal(got)
	}
}

func TestExampleDraft(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 3 Dialog\n### Examples\nWide\n## Task 4 Next")
	defer output(t, c.cmd("server-stop"))
	c.run("example-add", "3", "Narrow")
	c.run("plan-approve", "--revision", "2")
	c.run("task-done", "3")
	approved := c.run("task-show", "3", "--json")
	if !strings.Contains(approved, `"examples":"Wide\n\nNarrow"`) || !strings.Contains(approved, `"status":"closed"`) {
		t.Fatal(approved)
	}
	before := c.run("session-history", "--json")
	c.reject("example not found", "example-edit", "44", "Missing")
	c.reject("example not found", "example-delete", "44")
	for _, args := range [][]string{{"example-edit", "2", "\t\n"}, {"example-edit", "2", "\x1b"}, {"example-delete", "0"}} {
		cmd := c.cmd(append(args, "--session-id", c.id)...)
		if _, err := cmd.Output(); err == nil || cmd.ProcessState.ExitCode() != 2 {
			t.Fatal(args)
		}
	}
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	c.run("task-move", "3", "--position", "2")
	if got := c.run("example-edit", "2", "Compact", "--json"); !strings.Contains(got, `"example_id":2`) || !strings.Contains(got, `"revision":4,"approval":"pending","task_id":3`) {
		t.Fatal(got)
	}
	c.run("example-add", "4", "Discarded")
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	if got := c.run("example-list", "3"); got != "#1 Wide\n#2 Compact\n" {
		t.Fatal(got)
	}
	if got := c.run("task-show", "3", "--json"); got != approved {
		t.Fatal(got)
	}
	c.run("plan-discard", "--revision", "5")
	if got := c.run("example-list", "3"); got != "#1 Wide\n#2 Narrow\n" {
		t.Fatal(got)
	}
	c.reject("example not found", "example-delete", "3")
	if got := c.run("example-edit", "2", "Revised"); got != "6 pending\n" {
		t.Fatal(got)
	}
	if got := c.run("task-show", "3", "--json"); got != approved {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "6")
	if got := c.run("task-show", "3", "--json"); !strings.Contains(got, `"status":"closed"`) || !strings.Contains(got, `"examples":"Wide\n\nRevised","criteria":[],"session_checks":null,"checks":null`) {
		t.Fatal(got)
	}
	c.run("example-delete", "1")
	if got := c.run("example-list", "3"); got != "#2 Revised\n" {
		t.Fatal(got)
	}
	c.run("example-delete", "2")
	if got := c.run("example-list", "3", "--json"); !strings.Contains(got, `"examples":[]`) {
		t.Fatal(got)
	}
	c.views([]string{"Dialog", "Next"}, []string{"Examples", "Wide", "Revised"})
	c.run("plan-approve", "--revision", "8")
	if got := c.run("task-show", "3", "--json"); !strings.Contains(got, `"examples":null`) || !strings.Contains(got, `"status":"closed"`) {
		t.Fatal(got)
	}
	if got := c.run("example-add", "3", "Fresh"); got != "4\n" {
		t.Fatal(got)
	}
	if got := c.run("plan-export", "--revision", "4"); !strings.Contains(got, "Wide") || !strings.Contains(got, "Compact") || strings.Contains(got, "Narrow") {
		t.Fatal(got)
	}
	if got := c.run("session-history", "3", "--json"); strings.Count(got, "example-edited") != 2 || strings.Count(got, "example-deleted") != 2 {
		t.Fatal(got)
	}
}
