package rpc_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestExampleRPC(t *testing.T) {
	_, db := stepServer(t, time.Now)
	server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		EditPlan: store.EditPlan(db, time.Now), ListPlan: store.ListPlan(db),
		TrackQuery: store.TrackQuery(db, time.Now), History: store.History(db),
	})
	const session = `{"session_id":"` + stepSession + `"`
	if got := sendStep(server, "task.add", session+`,"summary":"One"}`).Body.String(); !strings.Contains(got, `"task_id":4`) {
		t.Fatal(got)
	}
	const task = session + `,"task_id":4`
	for _, bad := range []string{
		task + `}`, task + `,"text":null}`, task + `,"text":" "}`, task + `,"text":"\u001b"}`,
		task + `,"text":"A","example_id":1}`, task + `,"text":"A","criterion_id":1}`,
		task + `,"text":"A","task_id":4}`, session + `,"text":"A"}`, `{"task_id":4,"text":"A"}`,
	} {
		if got := sendStep(server, "example.add", bad).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(bad, got)
		}
	}
	for _, bad := range []string{session + `}`, task + `,"text":"A"}`, task + `,"example_id":1}`} {
		if got := sendStep(server, "example.list", bad).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(bad, got)
		}
	}
	if got := sendStep(server, "example.add", task+`,"text":"A"}`).Body.String(); !strings.Contains(got, `"example_id":1`) || !strings.Contains(got, `"revision":2`) {
		t.Fatal(got)
	}
	if got := sendStep(server, "example.list", task+"}").Body.String(); !strings.Contains(got, `"examples":[{"id":1,"text":"A"}]`) {
		t.Fatal(got)
	}
}

func TestExampleStoredSection(t *testing.T) {
	_, db := stepServer(t, time.Now)
	const legacy = `{"Goal":"Reader","Context":"","Shared":null,"Tasks":[{"ImportedClosed":false,"ID":3,"Summary":"Dialog","Details":"","Sections":[{"Title":"Examples","Body":"  First\n  Second"}]}]}`
	if _, err := db.Exec("INSERT INTO plans VALUES (?,1,?)", stepSession, legacy); err != nil {
		t.Fatal(err)
	}
	server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		EditPlan: store.EditPlan(db, time.Now), ListPlan: store.ListPlan(db),
		TrackQuery: store.TrackQuery(db, time.Now), History: store.History(db),
		ImportPlan: store.ImportPlan(db, time.Now), ReadPlan: store.ReadPlan(db),
	})
	const session = `{"session_id":"` + stepSession + `"`
	const task = session + `,"task_id":3`
	const original = `"examples":[{"id":1,"text":"  First\n  Second"}]`
	list := func(want string) {
		t.Helper()
		if got := sendStep(server, "example.list", task+"}").Body.String(); !strings.Contains(got, want) {
			t.Fatal(got)
		}
	}
	list(original)
	if got := sendStep(server, "task.edit", task+`,"summary":"Revised"}`).Body.String(); !strings.Contains(got, `"revision":2`) {
		t.Fatal(got)
	}
	list(original)
	if got := sendStep(server, "example.add", task+`,"text":"Narrow"}`).Body.String(); !strings.Contains(got, `"example_id":2`) {
		t.Fatal(got)
	}
	const both = `"examples":[{"id":1,"text":"  First\n  Second"},{"id":2,"text":"Narrow"}]`
	list(both)
	reply := sendStep(server, "plan.export", session+"}").Body.String()
	var exported struct{ Result rpc.PlanExportResult }
	if err := json.Unmarshal([]byte(reply), &exported); err != nil || exported.Result.Markdown == "" {
		t.Fatal(reply)
	}
	body, err := json.Marshal(rpc.PlanImportParams{SessionID: stepSession, Markdown: exported.Result.Markdown})
	if err != nil {
		t.Fatal(err)
	}
	if got := sendStep(server, "plan.import", string(body)).Body.String(); !strings.Contains(got, `"revision":4`) {
		t.Fatal(got)
	}
	list(both)
}

func TestExampleEditRPC(t *testing.T) {
	_, db := stepServer(t, time.Now)
	const legacy = `{"Goal":"Reader","Tasks":[{"ID":3,"Summary":"Dialog","Sections":[{"Title":"Examples","Body":"First"}]}]}`
	if _, err := db.Exec("INSERT INTO plans VALUES (?,1,?)", stepSession, legacy); err != nil {
		t.Fatal(err)
	}
	server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		EditPlan: store.EditPlan(db, time.Now), ListPlan: store.ListPlan(db),
		TrackQuery: store.TrackQuery(db, time.Now), History: store.History(db),
	})
	const session = `{"session_id":"` + stepSession + `"`
	const example = session + `,"example_id":1`
	for _, bad := range []string{
		example + `}`, example + `,"text":null}`, example + `,"text":" "}`, example + `,"text":"A","task_id":3}`,
		example + `,"text":"A","requirement_id":1}`, session + `,"example_id":0,"text":"A"}`,
	} {
		if got := sendStep(server, "example.edit", bad).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(bad, got)
		}
	}
	if got := sendStep(server, "example.delete", example+`,"text":"A"}`).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
		t.Fatal(got)
	}
	if got := sendStep(server, "example.delete", session+`,"example_id":2}`).Body.String(); !hasErrorCode(got, rpc.CodeExampleNotFound) {
		t.Fatal(got)
	}
	if got := sendStep(server, "example.edit", example+`,"text":"Revised"}`).Body.String(); !strings.Contains(got, `"example_id":1`) || !strings.Contains(got, `"revision":2`) {
		t.Fatal(got)
	}
	if got := sendStep(server, "example.list", session+`,"task_id":3}`).Body.String(); !strings.Contains(got, `"examples":[{"id":1,"text":"Revised"}]`) {
		t.Fatal(got)
	}
}

func TestExampleLiteralImport(t *testing.T) {
	_, db := stepServer(t, time.Now)
	server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		ImportPlan: store.ImportPlan(db, time.Now), ListPlan: store.ListPlan(db),
		TrackQuery: store.TrackQuery(db, time.Now), History: store.History(db),
	})
	const task = `{"session_id":"` + stepSession + `","task_id":3}`
	for _, body := range []string{
		"- [x] Literal\n- [ ] Still a sample",
		"~~~wip-example\n~~~inner\n- [x] Literal\n~~~",
	} {
		params, err := json.Marshal(rpc.PlanImportParams{SessionID: stepSession, Markdown: "# Reader\n## Task 3 Dialog\n### Examples\n" + body + "\n## Task 7 Neighbor"})
		if err != nil {
			t.Fatal(err)
		}
		if got := sendStep(server, "plan.import", string(params)).Body.String(); !strings.Contains(got, `"approval":"pending"`) {
			t.Fatal(got)
		}
		got := sendStep(server, "example.list", task).Body.String()
		if !strings.Contains(got, `"text":"`+strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(body, "~~~wip-example\n"), "\n~~~"), "\n", `\n`)+`"`) {
			t.Fatal(got)
		}
	}
}

func TestExampleLegacyFence(t *testing.T) {
	_, db := stepServer(t, time.Now)
	const legacy = `{"Goal":"Reader","Tasks":[{"ID":3,"Summary":"Dialog","Sections":[{"Title":"Examples","Body":"~~~wip-example\n  > Alpha\n~~~"}]}]}`
	if _, err := db.Exec("INSERT INTO plans VALUES (?,1,?)", stepSession, legacy); err != nil {
		t.Fatal(err)
	}
	server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		EditPlan: store.EditPlan(db, time.Now), ListPlan: store.ListPlan(db),
		TrackQuery: store.TrackQuery(db, time.Now), History: store.History(db),
		ImportPlan: store.ImportPlan(db, time.Now), ReadPlan: store.ReadPlan(db),
	})
	const session = `{"session_id":"` + stepSession + `"`
	const task = session + `,"task_id":3`
	const literal = "~~~wip-example\n  > Alpha\n~~~"
	check := func() {
		t.Helper()
		var listed struct{ Result rpc.PlanList }
		raw := sendStep(server, "example.list", task+"}").Body.String()
		if json.Unmarshal([]byte(raw), &listed) != nil || listed.Result.Examples == nil || len(*listed.Result.Examples) != 1 || (*listed.Result.Examples)[0] != (rpc.Rule{ID: 1, Text: literal}) {
			t.Fatal(raw)
		}
	}
	check()
	if got := sendStep(server, "task.edit", task+`,"summary":"Revised"}`).Body.String(); !strings.Contains(got, `"revision":2`) {
		t.Fatal(got)
	}
	check()
	for _, version := range []string{"1", "2"} {
		var exported struct{ Result rpc.PlanExportResult }
		raw := sendStep(server, "plan.export", session+`,"revision":`+version+"}").Body.String()
		if json.Unmarshal([]byte(raw), &exported) != nil || !strings.Contains(exported.Result.Markdown, literal) {
			t.Fatal(raw)
		}
		body, err := json.Marshal(rpc.PlanImportParams{SessionID: stepSession, Markdown: exported.Result.Markdown})
		if err != nil {
			t.Fatal(err)
		}
		if got := sendStep(server, "plan.import", string(body)).Body.String(); !strings.Contains(got, `"approval":"pending"`) {
			t.Fatal(got)
		}
		check()
	}
}
