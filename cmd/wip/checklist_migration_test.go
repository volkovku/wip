package main_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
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

const groupedChecklist = "# Goal\n## Acceptance criteria\n- Task 2: Visible\n- Repeat\n- Repeat\n" +
	"### Resize\n- Keep selection\n  after resize\n- Keep focus\n  ```text\n  - example\n  ### Fake\n  ```\n" +
	"### Close\n- Hide preview\n## Implementation\n- [ ] Prepare\n- [ ] Resize\n## Checkpoint\nPreserve this note."

func TestStoredCriterionItems(t *testing.T) {
	c := newEditor(t, groupedChecklist)
	defer output(t, c.cmd("server-stop"))
	raw := c.run("plan-validate", "--json")
	var result rpc.PlanValidation
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatal(err)
	}
	const original = "````text\n- Task 2: Visible\n- Repeat\n- Repeat\n\n### Resize\n- Keep selection\n  after resize\n- Keep focus\n  ```text\n  - example\n  ### Fake\n  ```\n\n### Close\n- Hide preview\n````"
	if result.Revision != 1 || result.Status != "unresolved" || result.Unmapped != original {
		t.Fatal(raw)
	}
	const items = `"unmapped_items":[{"item":1,"text":"Task 2: Visible"},{"item":2,"text":"Repeat"},{"item":3,"text":"Repeat"},{"item":4,"text":"Resize\nKeep selection\nafter resize"},{"item":5,"text":"Resize\nKeep focus\n` + "\x60\x60\x60" + `text\n- example\n### Fake\n` + "\x60\x60\x60" + `"},{"item":6,"text":"Close\nHide preview"}]`
	if !strings.Contains(raw, items) {
		t.Fatal(raw)
	}
	if got := c.run("plan-validate"); !strings.Contains(got, "2. Repeat\n3. Repeat\n4. Resize\nKeep selection\nafter resize") || !strings.Contains(got, "6. Close\nHide preview") {
		t.Fatal(got)
	}
}

func TestUnmappedMultilineCriteria(t *testing.T) {
	const source = "# Goal\n## Acceptance criteria\n- Task 2: Visible\n- Repeat\n  after resize\n- Repeat\n  on close\n## Implementation\n- [ ] Prepare\n- [ ] Resize"
	c := newEditor(t, source)
	defer output(t, c.cmd("server-stop"))
	raw := c.run("plan-validate", "--json")
	for _, expected := range []string{
		`"criteria":[{"id":1,"text":"Visible"}]`,
		`"unmapped_items":[{"item":1,"text":"Repeat\nafter resize"},{"item":2,"text":"Repeat\non close"}]`,
	} {
		if !strings.Contains(raw, expected) {
			t.Fatal(raw)
		}
	}
}

func TestCriterionMap(t *testing.T) {
	source := strings.NewReplacer("- Task 2: Visible\n", "", "- [ ] Resize\n", "- [ ] Resize\n  - Criterion: Visible\n  - Check: focused\n").Replace(groupedChecklist)
	c := newEditor(t, source)
	defer output(t, c.cmd("server-stop"))
	path := c.cmd("server-state").Dir + "/input.md"
	before := c.run("session-history", "--json")
	c.reject("item not found", "criterion-map", "6", "--task-id", "2", "--revision", "1")
	c.reject("task not found", "criterion-map", "1", "--task-id", "99", "--revision", "1")
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	if got := c.run("criterion-map", "2", "--task-id", "2", "--revision", "1", "--json"); !strings.Contains(got, `"criterion_id":2`) || !strings.Contains(got, `"revision":2,"approval":"pending","task_id":2`) {
		t.Fatal(got)
	}
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	before = c.run("session-history", "--json")
	c.reject("superseded revision", "criterion-map", "2", "--task-id", "2", "--revision", "1")
	c.reject("unmapped criteria", "plan-approve", "--revision", "2")
	if got := c.run("session-history", "--json"); got != before || strings.Count(got, "criterion-mapped") != 1 {
		t.Fatal(got)
	}
	if got := c.run("plan-validate", "--json"); !strings.Contains(got, `"status":"unresolved"`) ||
		!strings.Contains(got, `"unmapped_items":[{"item":1,"text":"Repeat"},{"item":2,"text":"Resize\nKeep selection\nafter resize"}`) {
		t.Fatal(got)
	}
	if got := c.run("plan-preview"); !strings.Contains(got, "criterion-map") || !strings.Contains(got, "Preserve this note.") {
		t.Fatal(got)
	}
	for i, revision := range []string{"2", "3", "4", "5"} {
		if got := c.run("criterion-map", "1", "--task-id", "2", "--revision", revision); got != []string{"3\n", "4\n", "5\n", "6\n"}[i] {
			t.Fatal(got)
		}
	}
	if got := c.run("plan-validate", "--json"); !strings.Contains(got, `"revision":6,"approval":"pending","status":"ready"`) || strings.Contains(got, "unmapped") ||
		!strings.Contains(got, `"criteria":[{"id":1,"text":"Visible"},{"id":2,"text":"Repeat"},{"id":3,"text":"Repeat"},{"id":4,"text":"Resize\nKeep selection\nafter resize"}`) ||
		!strings.Contains(got, `"id":6,"text":"Close\nHide preview"`) || !strings.Contains(got, `"checks":["focused"]`) {
		t.Fatal(got)
	}
	if got := c.run("plan-preview"); strings.Contains(got, "Unmapped criteria") || !strings.Contains(got, "Preserve this note.") || !strings.Contains(got, "### Fake") {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "6")
	report := strings.NewReplacer("failed", "passed", "Check the highlight and counter.", "focused", `"revision":1`, `"revision":6`).Replace(failedCheck)
	c.run("task-check", "2", report)
	for _, id := range []string{"1", "2", "3", "4", "5", "6"} {
		c.reject("criterion_id "+id+" is missing", "task-done", "2")
		c.run("task-check", "2", strings.TrimSuffix(report, "}")+`,"criterion_id":`+id+"}")
	}
	c.run("task-done", "2")
	if data, err := os.ReadFile(path); err != nil || string(data) != source {
		t.Fatal(err, string(data))
	}
}

func TestCriterionMapDraft(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First\n## Task 2 Second\n### Requires\n- 1")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	path := c.cmd("server-state").Dir + "/draft.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Unmapped criteria\n- New\n## Task 1 First\n## Task 2 Second"), 0600); err != nil {
		t.Fatal(err)
	}
	c.run("plan-import", path)
	c.run("criterion-map", "1", "--revision", "2", "--task-id", "1")
	if got := c.run("task-show", "1", "--json"); strings.Contains(got, "New") || !strings.Contains(got, "closed") {
		t.Fatal(got)
	}
	if got := c.run("plan-validate", "--json"); !strings.Contains(got, `"requires":[1]`) || !strings.Contains(got, `"active_revision":1`) {
		t.Fatal(got)
	}
	c.run("plan-discard", "--revision", "3")
	c.run("plan-import", path)
	if got := c.run("criterion-map", "1", "--revision", "4", "--task-id", "1"); got != "2\n" {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "5")
	c.reject("criterion_id 2 is missing", "task-done", "1")
}

func TestCriterionMapMixedLists(t *testing.T) {
	const source = "# Goal\n## Acceptance criteria\n### Group\n```text\n- Fake\n### Example\n```\n\n- First\n* Second\n- Third\n## Implementation\n- [ ] Prepare"
	c := newEditor(t, source)
	defer output(t, c.cmd("server-stop"))
	const items = `"unmapped_items":[{"item":1,"text":"Group\nFirst"},{"item":2,"text":"Group\nSecond"},{"item":3,"text":"Group\nThird"}]`
	if got := c.run("plan-validate", "--json"); !strings.Contains(got, items) {
		t.Fatal(got)
	}
	for _, revision := range []string{"1", "2", "3"} {
		c.run("criterion-map", "1", "--task-id", "1", "--revision", revision)
	}
	if got := c.run("plan-preview"); strings.Contains(got, "Unmapped criteria") || !strings.Contains(got, "- Fake\n### Example") {
		t.Fatal(got)
	}
}

func TestCriterionMapLiteralMarkdown(t *testing.T) {
	const source = "# Goal\n## Acceptance criteria\n### Group\n- ### Task header\n- Move\n  - [x] Example\n- Keep\n\n```text\n## Task 9 Fake\n- [x] Another example\n```\n## Implementation\n- [ ] Prepare"
	c := newEditor(t, source)
	defer output(t, c.cmd("server-stop"))
	for i, revision := range []string{"1", "2", "3"} {
		raw := c.run("plan-validate", "--json")
		if !strings.Contains(raw, []string{`"item":1,"text":"Group\n### Task header"`, `"item":1,"text":"Group\nMove\n- [x] Example"`, `"item":1,"text":"Group\nKeep`}[i]) || strings.Contains(raw, `"item":4`) {
			t.Fatal(raw)
		}
		c.run("criterion-map", "1", "--task-id", "1", "--revision", revision)
	}
	doc := c.run("plan-export")
	for _, want := range []string{"### Criterion 1\n````text\nGroup\n### Task header\n````", "### Criterion 2\n````text\nGroup\nMove\n- [x] Example\n````", "### Criterion 3\nGroup\nKeep", "## Task 9 Fake", "- [x] Another example"} {
		if !strings.Contains(doc, want) {
			t.Fatal(doc)
		}
	}
	if strings.Contains(doc, "Unmapped criteria") {
		t.Fatal(doc)
	}
	c.run("plan-approve", "--revision", "4")
	if got := c.run("task-list"); got != "#1 open Prepare\n" {
		t.Fatal(got)
	}
}

func TestCriterionMapGroupNotes(t *testing.T) {
	const source = "# Goal\n## Acceptance criteria\n### First group\nIntroductory note.\n\n```text\n- Fake item\n```\n\n- Keep\n- Move\n### Second group\n- Review\n### Prose\nA complete sentence.\n## Implementation\n- [ ] Prepare"
	c := newEditor(t, source)
	defer output(t, c.cmd("server-stop"))
	want := []string{"First group\nKeep", "First group\nMove", "Second group\nReview", "Prose\nA complete sentence."}
	for i, revision := range []string{"1", "2", "3", "4", "5"} {
		raw := c.run("plan-validate", "--json")
		var result rpc.PlanValidation
		if err := json.Unmarshal([]byte(raw), &result); err != nil || len(result.UnmappedItems) != len(want[i:]) {
			t.Fatal(raw, err)
		}
		for j, item := range result.UnmappedItems {
			if item.Item != j+1 || item.Text != want[i+j] {
				t.Fatal(raw)
			}
		}
		if i < len(want) {
			c.run("criterion-map", "1", "--task-id", "1", "--revision", revision)
		}
	}
	doc := c.run("plan-export")
	if strings.Contains(doc, "Unmapped criteria") || strings.Count(doc, "### Criterion ") != 4 ||
		!strings.Contains(doc, "### First group\nIntroductory note.\n\n```text\n- Fake item\n```") {
		t.Fatal(doc)
	}
	c.run("plan-approve", "--revision", "5")
}

func TestCriterionMapStandaloneExamples(t *testing.T) {
	const example = "### Example\n```text\n- Fake\n### Heading\n```"
	const task = "\n## Implementation\n- [ ] Prepare"
	for _, tc := range []struct {
		name, source, item, literal string
	}{
		{"grouped", "# Goal\n## Acceptance criteria\n" + example + "\n### Real\n- Visible" + task, "Real\nVisible", example},
		{"example only", "# Goal\n## Acceptance criteria\n" + example + task, "", example},
		{"bare hyphen", "# Goal\n## Acceptance criteria\n-" + task, "-", "-"},
		{"canonical", "# Goal\n## Unmapped criteria\n-\n## Task 1 Prepare", "-", "-"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newEditor(t, tc.source)
			defer output(t, c.cmd("server-stop"))
			raw := c.run("plan-validate", "--json")
			var validation rpc.PlanValidation
			if err := json.Unmarshal([]byte(raw), &validation); err != nil {
				t.Fatal(err)
			}
			revision := "1"
			if tc.item != "" {
				if validation.Status != "unresolved" || len(validation.UnmappedItems) != 1 || validation.UnmappedItems[0].Text != tc.item {
					t.Fatal(raw)
				}
				c.reject("unmapped criteria", "plan-approve", "--revision", "1")
				c.run("criterion-map", "1", "--task-id", "1", "--revision", "1")
				revision = "2"
			} else if validation.Status != "ready" || len(validation.UnmappedItems) != 0 {
				t.Fatal(raw)
			}
			doc := c.run("plan-export")
			if strings.Contains(doc, "Unmapped criteria") || !strings.Contains(doc, tc.literal) {
				t.Fatal(doc)
			}
			if got := c.run("plan-validate", "--json"); !strings.Contains(got, `"status":"ready"`) || strings.Contains(got, "unmapped") {
				t.Fatal(got)
			}
			c.run("plan-approve", "--revision", revision)
		})
	}
}

func TestCriterionMapWrappedExport(t *testing.T) {
	c := newEditor(t, groupedChecklist)
	defer output(t, c.cmd("server-stop"))
	export := c.run("plan-export")
	path := c.cmd("server-state").Dir + "/copy.md"
	if err := os.WriteFile(path, []byte(export), 0600); err != nil {
		t.Fatal(err)
	}
	before := c.run("plan-validate", "--json")
	c.run("plan-import", path)
	if got := c.run("plan-validate", "--json"); got != strings.Replace(before, `"revision":1`, `"revision":2`, 1) {
		t.Fatal(got)
	}
	c.reject("unmapped criteria", "plan-approve", "--revision", "2")
	c.run("criterion-map", "1", "--task-id", "1", "--revision", "2")
}

func TestCriterionMapFourBacktickFence(t *testing.T) {
	const code = "````go\n- Fake\n### Heading\n````"
	c := newEditor(t, "# Goal\n## Unmapped criteria\n- First\n\n"+code+"\n\n- Second\n## Task 1 Prepare")
	defer output(t, c.cmd("server-stop"))
	raw := c.run("plan-validate", "--json")
	var validation rpc.PlanValidation
	if err := json.Unmarshal([]byte(raw), &validation); err != nil || len(validation.UnmappedItems) != 2 ||
		!strings.HasPrefix(validation.UnmappedItems[0].Text, "First") || validation.UnmappedItems[1].Text != "Second" {
		t.Fatal(raw, err)
	}
	c.run("criterion-map", "1", "--task-id", "1", "--revision", "1")
	if got := c.run("plan-validate", "--json"); !strings.Contains(got, `"unmapped_items":[{"item":1,"text":"Second"}]`) {
		t.Fatal(got)
	}
	c.run("criterion-map", "1", "--task-id", "1", "--revision", "2")
	if got := c.run("plan-export"); strings.Count(got, code) != 1 || strings.Contains(got, "Unmapped criteria") {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "3")
}

func TestCriterionMapOrderedList(t *testing.T) {
	const source = "# Goal\n## Acceptance criteria\n### Hi\nIntro.\n1. One\n2. Two\n3. Three\n## Implementation\n- [ ] Prepare"
	c := newEditor(t, source)
	defer output(t, c.cmd("server-stop"))
	want := []string{"Hi\nOne", "Hi\nTwo", "Hi\nThree"}
	for i, revision := range []string{"1", "2", "3"} {
		raw := c.run("plan-validate", "--json")
		var result rpc.PlanValidation
		if err := json.Unmarshal([]byte(raw), &result); err != nil || len(result.UnmappedItems) != len(want[i:]) {
			t.Fatal(raw, err)
		}
		for j, item := range result.UnmappedItems {
			if item.Item != j+1 || item.Text != want[i+j] {
				t.Fatal(raw)
			}
		}
		c.run("criterion-map", "1", "--task-id", "1", "--revision", revision)
	}
	if got := c.run("plan-export"); !strings.Contains(got, "### Hi\nIntro.") || strings.Contains(got, "Unmapped criteria") {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "4")
}
