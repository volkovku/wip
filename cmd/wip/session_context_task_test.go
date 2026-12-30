package main_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func (c editorCLI) view(name string, args ...string) rpc.SessionContext {
	c.t.Helper()
	raw := c.run(append([]string{"session-context", "--view", name, "--json"}, args...)...)
	var got rpc.SessionContext
	if err := json.Unmarshal([]byte(raw), &got); err != nil || got.View == nil || got.SessionID != c.id {
		c.t.Fatal(err, raw)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil || len(fields["view"])+len(`,"view":`) > 16384 {
		c.t.Fatal(err, len(fields["view"]))
	}
	return got
}

const contextPlan = `# Keep focus
## Requirement 1
Keep navigation local
## Checks
- Build
## Task 1 Resize
## Task 2 Select
Keep the link
Check after resize
### Requires
- 1
### Requirement 2
Show selection
### Examples
Press Tab
### Criterion 1
The link stays visible
### Checks
- Open link
## Task 3 Retire`

func TestSessionContextTaskView(t *testing.T) {
	c := newEditor(t, "")
	defer output(t, c.cmd("server-stop"))
	if got := c.view("task"); got.Action != "import" || got.View.Contract != nil {
		t.Fatal(got)
	}
	c.stream("plan-import", contextPlan)
	if got := c.view("task", "--task-id", "2"); got.Action != "approve" || got.View.Contract != nil {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "1")
	c.run("task-start", "1", "--actor", "Ada")
	c.run("task-handoff", "2", `{"reporter":"Lin","done":["Read"],"remaining":["Test"],"decisions":[],"uncertainties":[]}`)
	c.run("task-block", "2", "--reason", "Wait")
	c.saveSnapshot(0, "A")
	selected := func() rpc.SessionContext { return c.view("task", "--task-id", "2") }
	before := c.run("session-history", "--json")
	got := selected()
	contract := got.View.Contract
	if got.Action != "continue" || got.Actor != "Ada" || *got.TaskID != 1 || got.Task.TaskID != 2 || got.Task.Status != "blocked" || contract == nil || contract.TaskID != 2 || contract.Revision != 1 || !slices.Equal(contract.Requires, []int64{1}) || !slices.Equal(contract.UnmetPrerequisites, []int64{1}) || !slices.Equal(contract.Checks, []string{"Open link"}) || !slices.Equal(contract.SessionChecks, []string{"Build"}) {
		t.Fatal(got, contract)
	}
	var detail rpc.TaskDetail
	if err := json.Unmarshal([]byte(c.run("task-show", "2", "--json")), &detail); err != nil || contract.Details != detail.Details || !reflect.DeepEqual(contract.SharedRequirements, detail.SharedRequirements) || !reflect.DeepEqual(contract.Requirements, detail.Requirements) || !reflect.DeepEqual(contract.Criteria, detail.Criteria) || !reflect.DeepEqual(contract.Examples, detail.Examples) || !reflect.DeepEqual(contract.Handoff, detail.Handoff) {
		t.Fatal(err, contract)
	}
	if text := c.run("session-context", "--view", "task", "--task-id", "2"); !strings.Contains(text, `Keep the link\nCheck after resize`) || !strings.Contains(text, "Show selection") || !strings.Contains(text, "Open link") {
		t.Fatal(text)
	}
	if !reflect.DeepEqual(got, selected()) || before != c.run("session-history", "--json") {
		t.Fatal("read changed state")
	}
	got.View = nil
	if !reflect.DeepEqual(got, c.context("--task-id", "2")) {
		t.Fatal("compact fields changed")
	}
	c.run("session-pause", "--reason", "Wait")
	if paused := selected(); paused.Action != "session-resume" || paused.Claims[0].Actor != "Ada" {
		t.Fatal(paused)
	}
	c.run("session-resume")
	c.stream("plan-import", questionPlan)
	if draft := selected(); draft.Action != "answer" || draft.Draft.Revision != 2 || !reflect.DeepEqual(draft.View.Contract, contract) {
		t.Fatal(draft)
	}
	c.run("plan-reject", "--revision", "2", "--reason", "No")
	rejected := selected()
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	if !reflect.DeepEqual(rejected, selected()) || !reflect.DeepEqual(rejected.View.Contract, contract) {
		t.Fatal(rejected)
	}
	c.run("plan-discard", "--revision", "2")
	c.reject("task not found", "session-context", "--view", "task", "--task-id", "99")
}

func TestSessionContextTaskBounds(t *testing.T) {
	huge := strings.Repeat("<界", 4000)
	c := newEditor(t, "# Focus\n## Task 1 Document\n"+huge+"\n### Requirement 1\nKeep this\n### Criterion 1\nStill visible")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	got := c.view("task")
	if got.View.Contract == nil || got.View.Contract.Details != "" || got.View.Omitted["details"] != 1 || len(got.View.Contract.Criteria) != 1 || len(got.View.FollowUp) != 1 || !strings.Contains(got.View.FollowUp[0], "task-show 1 --session-id "+c.id) {
		t.Fatal(got.View)
	}
	if text := c.run("session-context", "--view", "task"); !strings.Contains(text, "Omitted") || !strings.Contains(text, "task-show 1 --session-id "+c.id) {
		t.Fatal(text)
	}
	var detail rpc.TaskDetail
	if err := json.Unmarshal([]byte(c.run("task-show", "1", "--json")), &detail); err != nil || detail.SessionID != c.id || *detail.Revision != 1 || detail.TaskID != 1 || detail.Details != huge {
		t.Fatal(err)
	}
}

func TestSessionContextTaskSnapshot(t *testing.T) {
	c := newEditor(t, contextPlan)
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	first := c.view("task")
	c.run("task-start", "1", "--actor", "Ada", "--if-version", fmt.Sprint(first.Task.Version))
	before := c.run("session-history", "--json")
	c.reject("version changed", "task-done", "1", "--actor", "Ada", "--if-version", fmt.Sprint(first.Task.Version))
	c.reject("", "task-start", "1", "--actor", "Ben")
	if before != c.run("session-history", "--json") {
		t.Fatal("conflict changed workflow")
	}
	c.run("task-done", "1", "--actor", "Ben")
	second := strings.NewReplacer("Keep focus", "Keep position", "Keep the link", "Keep the row", "- 1\n### Requirement", "- 3\n### Requirement", "- Build", "- Compile").Replace(contextPlan)
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.stream("plan-import", second)
		c.run("plan-approve", "--revision", "2")
	}()
	for i := 0; i < 8; i++ {
		got := c.view("task", "--task-id", "2")
		contract := got.View.Contract
		if contract == nil || contract.Revision != *got.Revision {
			t.Fatal(got)
		}
		switch *got.Revision {
		case 1:
			if got.Goal != "Keep focus" || contract.Details != "Keep the link\nCheck after resize" || !slices.Equal(contract.Requires, []int64{1}) || !slices.Equal(contract.SessionChecks, []string{"Build"}) {
				t.Fatal(got, contract)
			}
		case 2:
			if got.Goal != "Keep position" || contract.Details != "Keep the row\nCheck after resize" || !slices.Equal(contract.Requires, []int64{3}) || !slices.Equal(contract.SessionChecks, []string{"Compile"}) {
				t.Fatal(got, contract)
			}
		default:
			t.Fatal(got)
		}
	}
	<-done
}

func TestSessionContextTaskManyPrerequisites(t *testing.T) {
	c := newEditor(t, "# Reader\n## Task 1 One\n## Task 2 Two\n## Task 3 Three\n## Task 4 Four\n## Task 5 Five\n### Requires\n- 1\n- 2\n- 3\n- 4")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	got := c.view("task", "--task-id", "5")
	if got.Task.OmittedPrerequisites != 1 || !slices.Equal(got.View.Contract.UnmetPrerequisites, []int64{1, 2, 3, 4}) {
		t.Fatal(got)
	}
	c.stream("plan-import", "# Reader\n## Task 1 One")
	c.run("plan-approve", "--revision", "2")
	c.reject("task not found", "session-context", "--view", "task", "--task-id", "5")
}

func TestSessionContextGuardedBlock(t *testing.T) {
	c := newEditor(t, "# Focus\n## Task 1 Resize")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	open := c.view("task")
	version := fmt.Sprint(open.Task.Version)
	step := strings.TrimSpace(c.run("task-start", "1", "--actor", "Ada", "--if-version", version))
	active := c.context()
	if active.Action != "continue" || active.Actor != "Ada" || active.Task.Claim.Actor != "Ada" || fmt.Sprint(active.Task.Claim.StepID) != step {
		t.Fatal(active)
	}
	version = fmt.Sprint(active.Task.Version)
	c.run("task-block", "1", "--actor", "Ada", "--reason", "Wait", "--if-version", version)
	blocked := c.context("--task-id", "1")
	if blocked.Action != "blocked" || blocked.Task.Claim.Actor != "Ada" || fmt.Sprint(blocked.Task.Claim.StepID) != step || blocked.Task.Status != "blocked" || blocked.Task.BlockReason == nil || *blocked.Task.BlockReason != "Wait" || blocked.Task.Version <= active.Task.Version {
		t.Fatal(blocked)
	}
	before := c.run("session-history", "--json")
	c.reject("version changed", "task-unblock", "1", "--actor", "Ada", "--if-version", version)
	if c.run("session-history", "--json") != before {
		t.Fatal("stale unblock added a workflow event")
	}
	c.run("task-unblock", "1", "--actor", "Ada", "--if-version", fmt.Sprint(blocked.Task.Version))
	resumed := c.context()
	if resumed.Action != "continue" || resumed.Actor != "Ada" || resumed.Task.Claim.Actor != "Ada" || fmt.Sprint(resumed.Task.Claim.StepID) != step || resumed.Task.Version <= blocked.Task.Version {
		t.Fatal(resumed)
	}
}
