package main_test

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestExampleAdd(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 3 First\n### Examples\nKeep this\n## Task 8 Second")
	defer output(t, c.cmd("server-stop"))
	if got := c.run("example-list", "3"); got != "#1 Keep this\n" {
		t.Fatal(got)
	}
	if got := c.run("example-list", "8", "--json"); !strings.Contains(got, `"examples":[]`) {
		t.Fatal(got)
	}
	if got := c.run("example-add", "8", "Other"); got != "2\n" {
		t.Fatal(got)
	}
	const text = "  ┌─────┐\n  │ > A │  \n  └─────┘"
	var edit rpc.EditResult
	if raw := c.run("example-add", "3", text, "--json"); json.Unmarshal([]byte(raw), &edit) != nil || edit.ExampleID != 3 || edit.TaskID != 3 || edit.Revision != 3 || edit.Approval != "pending" || edit.SessionID != c.id {
		t.Fatal(raw)
	}
	before := c.run("session-history", "--json")
	if got := c.run("example-list", "3"); got != "#1 Keep this\n#3 "+text+"\n" {
		t.Fatal(got)
	}
	if got := c.run("example-list", "3", "--json"); !strings.Contains(got, `"examples":[{"id":1,"text":"Keep this"},{"id":3,"text":"  ┌─────┐\n  │ \u003e A │  \n  └─────┘"}]`) || strings.Contains(got, "Other") {
		t.Fatal(got)
	}
	c.reject("task not found", "example-list", "9")
	c.reject("task not found", "example-add", "9", "Missing")
	bad := c.cmd("example-add", "3", " \n\t", "--session-id", c.id)
	if _, err := bad.Output(); err == nil || bad.ProcessState.ExitCode() != 2 {
		t.Fatal("blank example accepted")
	}
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	var show rpc.TaskDetail
	if raw := c.run("task-show", "3", "--json"); json.Unmarshal([]byte(raw), &show) != nil || show.Examples == nil || *show.Examples != "Keep this\n\n"+text || len(show.Criteria) != 0 || show.Checks != nil {
		t.Fatal(raw)
	}
	var history rpc.History
	if json.Unmarshal([]byte(before), &history) != nil || len(history.Events) != 4 {
		t.Fatal(before)
	}
	last := history.Events[3]
	if last.Kind != "example-added" || last.TaskID == nil || *last.TaskID != 3 || last.Revision == nil || *last.Revision != 3 || last.ID != show.Version {
		t.Fatal(last)
	}
	var log rpc.History
	raw := c.run("session-history", "--commands", "--json")
	if json.Unmarshal([]byte(raw), &log) != nil || log.Commands == nil || strings.Contains(raw, "Keep this") || strings.Contains(raw, "┌") {
		t.Fatal(raw)
	}
	var linked, rejected, listed bool
	for _, row := range log.Commands.Rows {
		if row.Command == "example-add" && row.TaskID != nil && *row.TaskID == 3 {
			linked = linked || row.Outcome == "succeeded" && row.ID == last.InvocationID
			rejected = rejected || row.Outcome == "rejected" && row.Origin == "client"
		}
		if row.Command == "example-list" && row.TaskID != nil && *row.TaskID == 3 && row.Outcome == "succeeded" {
			listed = true
		}
	}
	if !linked || !rejected || !listed {
		t.Fatal(raw)
	}
}

func TestExamplePresentation(t *testing.T) {
	var requests atomic.Int64
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
	}))
	defer target.Close()
	c := newEditor(t, "# Goal\n## Task 3 Dialog\n## Task 7 Neighbor")
	defer output(t, c.cmd("server-stop"))
	wide := "\n  ┌─────────────────────┐\n  │ > Alpha   Beta      │\n  │ Enter  Save   q Quit│\n  └─────────────────────┘\n"
	narrow := "  ┌───────────┐\n  │ > Alpha   │\n  │ Enter Save│\n  │ q    Quit │\n  └───────────┘  \n\n" +
		"## Task 9 Hidden\n### Checks\n- [x] Literal\n```\n~~~\n~~~~wip-example\n```\n" +
		`<img src="` + target.URL + `"><script>alert(1)</script> [link](` + target.URL + ")\n"
	c.run("example-add", "3", wide)
	c.run("example-add", "3", narrow)
	c.run("plan-approve", "--revision", "3")
	md := c.run("plan-export")
	if strings.Count(md, "### Examples\n") != 1 || !strings.Contains(md, wide) || !strings.Contains(md, narrow) || !strings.HasSuffix(md, "## Task 7 Neighbor\n") {
		t.Fatal("export lost a layout or changed the task order")
	}
	path := c.cmd("server-state").Dir + "/roundtrip.md"
	if err := os.WriteFile(path, []byte(md), 0600); err != nil {
		t.Fatal(err)
	}
	c.run("plan-import", path)
	var listed rpc.PlanList
	if raw := c.run("example-list", "3", "--json"); json.Unmarshal([]byte(raw), &listed) != nil || listed.Examples == nil || len(*listed.Examples) != 2 || (*listed.Examples)[0] != (rpc.Rule{ID: 1, Text: wide}) || (*listed.Examples)[1] != (rpc.Rule{ID: 2, Text: narrow}) {
		t.Fatal("example boundaries, IDs or text changed on import")
	}
	c.run("plan-approve", "--revision", "4")
	if got := c.run("task-list"); got != "#3 open Dialog\n#7 open Neighbor\n" {
		t.Fatal(got)
	}
	var show rpc.TaskDetail
	if raw := c.run("task-show", "3", "--json"); json.Unmarshal([]byte(raw), &show) != nil || show.Examples == nil || *show.Examples != wide+"\n\n"+narrow || show.Checks != nil || len(show.Criteria) != 0 {
		t.Fatal("examples became obligations or lost text")
	}
	output(t, c.cmd("server-stop"))
	base := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc")
	url := base + "/dashboard/session/" + c.id
	preview := c.run("plan-preview")
	if got := dashboardPage(t, url+"/plan", 200); previewContent(t, originalPreview(t, got)) != previewContent(t, preview) {
		t.Fatal("dashboard preview differs from CLI")
	}
	page := dashboardPage(t, url, 200)
	style := dashboardPage(t, base+"/dashboard/style.css", 200)
	for _, view := range []struct{ name, doc, css string }{{"preview", preview, preview}, {"dashboard", page, style}} {
		const opening = `<pre class="examples"><span>`
		_, rest, found := strings.Cut(view.doc, opening)
		body, _, closed := strings.Cut(rest, "</span></pre>")
		if !found || !closed || html.UnescapeString(body) != wide+"\n\n"+narrow || strings.Count(view.doc, opening) != 1 || strings.Contains(body, "<") || strings.Contains(view.doc, `src="`+target.URL) || strings.Contains(view.doc, `href="`+target.URL) {
			t.Errorf("%s lost example text or rendered markup", view.name)
		}
		_, rest, found = strings.Cut(view.css, "pre.examples {")
		rule, _, closed := strings.Cut(rest, "}")
		if !found || !closed || !strings.Contains(rule, "font-family: monospace") || !strings.Contains(rule, "white-space: pre;") || !strings.Contains(rule, "overflow-x: auto") {
			t.Errorf("%s does not preserve layout", view.name)
		}
	}
	before := c.run("session-history", "--json")
	if err := os.WriteFile(path, []byte("# Goal\n## Task 3 Dialog\n### Examples\n~~~wip-example\nUnclosed\n## Task 7 Neighbor"), 0600); err != nil {
		t.Fatal(err)
	}
	c.reject("invalid plan", "plan-import", path)
	c.reject("invalid plan", "task-edit", "3", "--details", "### Examples\nInjected")
	if got := c.run("session-history", "--json"); got != before || requests.Load() != 0 {
		t.Fatal("invalid input changed history or triggered a network request")
	}
}

func TestExampleBlankFirst(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 3 Dialog\n### Examples\nKeep this")
	defer output(t, c.cmd("server-stop"))
	path := c.cmd("server-state").Dir + "/blank.md"
	const doc = "# Goal\n## Task 3 Dialog\n### Examples\n~~~wip-example\n~~~\n\n~~~wip-example\nValid\n~~~\n"
	if err := os.WriteFile(path, []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}
	before := c.run("session-history", "--json")
	for command, hint := range map[string]string{"plan-validate": "Invalid plan", "plan-import": "invalid plan"} {
		c.reject(hint, command, path)
	}
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	if got := c.run("example-list", "3"); got != "#1 Keep this\n" {
		t.Fatal(got)
	}
}

func TestExampleTabs(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 3 Dialog\n\tDetails")
	defer output(t, c.cmd("server-stop"))
	const layout = "\t┌──────┐\n\t│  Go  │\t\\t\n\t└──────┘"
	c.run("example-add", "3", layout)
	if got := c.run("example-list", "3"); got != "#1 "+layout+"\n" {
		t.Fatalf("plain list %q", got)
	}
	if got := c.run("task-show", "3"); !strings.Contains(got, "Examples\n"+layout+"\n") || !strings.Contains(got, "\\tDetails") {
		t.Fatalf("plain task %q", got)
	}
	var listed rpc.PlanList
	if raw := c.run("example-list", "3", "--json"); json.Unmarshal([]byte(raw), &listed) != nil || listed.Examples == nil || len(*listed.Examples) != 1 || (*listed.Examples)[0].Text != layout {
		t.Fatal(raw)
	}
	var show rpc.TaskDetail
	if raw := c.run("task-show", "3", "--json"); json.Unmarshal([]byte(raw), &show) != nil || show.Examples == nil || *show.Examples != layout {
		t.Fatal(raw)
	}
}
