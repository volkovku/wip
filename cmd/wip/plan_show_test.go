package main_test

import (
	"strings"
	"testing"
)

func TestPlanShowScope(t *testing.T) {
	c := newEditor(t, "")
	defer output(t, c.cmd("server-stop"))
	c.reject("no plan", "plan-show")
	c.run("plan-edit", "--goal", "Read", "--description", "First line\nSecond line")
	if got := c.run("plan-show", "--json"); got != `{"session_id":"`+c.id+`","project_id":"editor","revision":1,"approval":"pending","goal":"Read","description":"First line\nSecond line","shared_requirements":[],"session_checks":[]}`+"\n" {
		t.Fatal(got)
	}
	c.reject("revision not found", "plan-show", "--revision", "2")
	c.run("plan-reject", "--revision", "1", "--reason", "private feedback")
	if got := c.run("plan-show"); got != "Revision 1 (rejected)\nRead\nFirst line\nSecond line\n" {
		t.Fatal(got)
	}
	c.run("task-add", "--summary", "Private task")
	c.run("requirement-add", "Keep links")
	c.run("requirement-add", "Private rule", "--task-id", "1")
	c.run("requirement-add", "Preserve order\nKeep all rows")
	c.run("example-add", "1", "Private example")
	c.run("check-add", "Go  test")
	c.run("check-add", "Private test", "--task-id", "1")
	c.run("check-add", "Build")
	const text = "Revision 9 (pending)\nRead\nFirst line\nSecond line\nRequirement 1: Keep links\nRequirement 3: Preserve order\nKeep all rows\nSession checks:\n  - Go test\n  - Build\n"
	if got := c.run("plan-show"); got != text {
		t.Fatal(got)
	}
	if got := c.run("plan-show", "--json"); got != `{"session_id":"`+c.id+`","project_id":"editor","revision":9,"approval":"pending","goal":"Read","description":"First line\nSecond line","shared_requirements":[{"id":1,"text":"Keep links"},{"id":3,"text":"Preserve order\nKeep all rows"}],"session_checks":["Go test","Build"]}`+"\n" {
		t.Fatal(got)
	}
}

func TestPlanShowDraft(t *testing.T) {
	c := newEditor(t, "# Approved goal\nFull scope\n\n## Requirement 7\nKeep all rows\n\n## Checks\n- Build\n\n## Task 1 Resize\nPrivate details")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	const active = "Revision 1 (approved)\nApproved goal\nFull scope\nRequirement 7: Keep all rows\nSession checks:\n  - Build\n"
	const proposal = "Narrow goal\nOnly resize\nRequirement 7: Keep one row\nSession checks:\n  - Suite\n"
	original := c.run("plan-show", "--json")
	if got := c.run("plan-show"); got != active {
		t.Fatal(got)
	}
	c.run("plan-edit", "--goal", "Narrow goal", "--description", "Only resize")
	c.run("requirement-edit", "7", "Keep one row")
	c.run("check-edit", "Build", "--new-name", "Suite")
	checkDraft := func(state string) {
		t.Helper()
		before := c.run("session-history", "--json")
		if got := c.run("plan-show"); got != "Revision 1 (approved)\nDraft 4 ("+state+")\n"+strings.TrimPrefix(active, "Revision 1 (approved)\n") {
			t.Fatal(got)
		}
		want := strings.Replace(original, `"goal":`, `"draft":{"revision":4,"approval":"`+state+`"},"goal":`, 1)
		if got := c.run("plan-show", "--json"); got != want || c.run("plan-show", "--json") != got {
			t.Fatal(got)
		}
		if got := c.run("plan-show", "--revision", "4"); got != "Revision 4 ("+state+")\nActive revision 1\n"+proposal {
			t.Fatal(got)
		}
		if got := c.run("plan-show", "--revision", "4", "--json"); got != `{"session_id":"`+c.id+`","project_id":"editor","active_revision":1,"revision":4,"approval":"`+state+`","goal":"Narrow goal","description":"Only resize","shared_requirements":[{"id":7,"text":"Keep one row"}],"session_checks":["Suite"]}`+"\n" {
			t.Fatal(got)
		}
		if got := c.run("plan-show", "--revision", "1", "--json"); got != original {
			t.Fatal(got)
		}
		if got := c.run("session-next", "--json"); !strings.Contains(got, `"goal":"Approved goal"`) {
			t.Fatal(got)
		}
		if got := c.run("task-show", "1", "--json"); !strings.Contains(got, "Keep all rows") || !strings.Contains(got, "Build") {
			t.Fatal(got)
		}
		if got := c.run("session-history", "--json"); got != before {
			t.Fatal(got)
		}
	}
	checkDraft("pending")
	for _, cmd := range []string{"plan-preview", "plan-export", "plan-validate"} {
		if got := c.run(cmd, "--json"); !strings.Contains(got, `"revision":4`) {
			t.Fatal(cmd, got)
		}
	}
	c.run("plan-reject", "--revision", "4", "--reason", "Private feedback")
	checkDraft("rejected")
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	checkDraft("rejected")
	c.run("plan-discard", "--revision", "4")
	if got := c.run("plan-show", "--json"); got != original {
		t.Fatal(got)
	}
	if got := c.run("plan-show", "--revision", "4"); got != "Revision 4 (discarded)\nActive revision 1\n"+proposal {
		t.Fatal(got)
	}
	c.run("plan-edit", "--goal", "Narrow goal", "--description", "Only resize")
	c.run("requirement-edit", "7", "Keep one row")
	c.run("check-edit", "Build", "--new-name", "Suite")
	c.run("plan-approve", "--revision", "7")
	if got := c.run("plan-show"); got != "Revision 7 (approved)\n"+proposal {
		t.Fatal(got)
	}
	approved := c.run("plan-show", "--json")
	c.run("task-done", "1")
	c.run("session-verify", `{"reporter":"Ada","revision":7,"name":"Suite","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:01:00Z","source_revision":"base","source_digest":"A"}`)
	c.run("session-review", `{"reporter":"Lin","revision":7,"decision":"approved","findings":[],"source_revision":"base","source_digest":"A"}`)
	c.run("session-finish")
	if got := c.run("plan-show", "--json"); got != approved {
		t.Fatal(got)
	}
	c.reject("revision not found", "plan-show", "--revision", "99")
	log := c.run("session-history", "--commands", "--json")
	if !strings.Contains(log, `"command":"plan-show"`) || !strings.Contains(log, `"outcome":"rejected"`) || strings.Contains(log, "Narrow goal") || strings.Contains(log, "Private feedback") {
		t.Fatal(log)
	}
}
