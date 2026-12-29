package rpc_test

import (
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

const checkpointB = `{"session_id":"` + stepSession + `","report":{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing","verified_snapshot":"/missing/B","verified_digest":"B","check_refs":[],"environment":{},"next_action":"Review"}}`

func TestCheckpointTaskDetailLimit(t *testing.T) {
	t.Parallel()
	server, _ := stepServer(t, time.Now)
	expectDoneCall(t, server, "plan.import", planThree, `"revision":1`)
	first := strings.ReplaceAll(checkpointB, "/missing/B", "/missing/A")
	first = strings.Replace(first, `"verified_digest":"B"`, `"verified_digest":"A"`, 1)
	expectDoneCall(t, server, "checkpoint.set", first, `"event_id":2`)
	report := strings.TrimSuffix(checkInput, "}") + `,"source_revision":"base","source_digest":"B"}`
	for _, name := range []string{"Build", "Test"} {
		large := strings.Replace(report, "go test ./...", name+strings.Repeat("<", 710000), 1)
		if got := sendStep(server, "task.check", taskCheckPrefix+large+"}").Body.String(); !strings.Contains(got, `"event_id":`) {
			t.Fatal(len(got))
		}
	}
	next := strings.Replace(checkpointB, `"if_event_id":0`, `"if_event_id":2`, 1)
	if got := sendStep(server, "checkpoint.set", next).Body.String(); !hasErrorCode(got, rpc.CodeTaskTooLarge) {
		t.Fatal(got)
	}
	expectDoneCall(t, server, "task.show", claimThree, `"status":"open"`)
}

func TestFirstCheckpointTaskDetailLimit(t *testing.T) {
	t.Parallel()
	server, _ := stepServer(t, time.Now)
	doc := strings.Replace(planThree, "Three", `Three\n### Criterion 1\nCorrect`, 1)
	expectDoneCall(t, server, "plan.import", doc, `"revision":1`)
	report := strings.TrimSuffix(checkInput, "}") + `,"source_revision":"base","source_digest":"B"}`
	large := strings.Replace(report, "go test ./...", strings.Repeat("<", 710000), 1)
	criterion := strings.TrimSuffix(large, "}") + `,"criterion_id":1}`
	for _, input := range []string{criterion, strings.TrimSuffix(checkInput, "}") + `,"criterion_id":1}`, large} {
		if got := sendStep(server, "task.check", taskCheckPrefix+input+"}").Body.String(); !strings.Contains(got, `"event_id":`) {
			t.Fatal(len(got))
		}
	}
	if got := sendStep(server, "checkpoint.set", checkpointB).Body.String(); !hasErrorCode(got, rpc.CodeTaskTooLarge) {
		t.Fatal(got)
	}
	expectDoneCall(t, server, "task.show", claimThree, `"status":"open"`)
}

func TestCheckpointUploadSize(t *testing.T) {
	initial, db := stepServer(t, time.Now)
	sendStep(initial, "plan.import", planThree)
	server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		SetCheckpoint:  store.SetCheckpoint(db, time.Now),
		ShowCheckpoint: store.ShowCheckpoint(db),
		TrackQuery:     store.TrackQuery(db, time.Now),
	})
	record := func(raw string) string {
		return sendStep(server, "checkpoint.set", `{"session_id":"`+stepSession+`","report":`+raw+`}`).Body.String()
	}
	prefix := `{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing","check_refs":[],"environment":{},"next_action":"`
	raw := prefix + strings.Repeat("&", 1<<20-len(prefix)-2) + `"}`
	if !hasErrorCode(record(strings.Replace(raw, "&", "&&", 1)), rpc.CodeInvalidParams) {
		t.Fatal("oversized report accepted")
	}
	if got := record(raw); !strings.Contains(got, `"event_id":`) {
		t.Fatal("exactly 1 MiB rejected")
	}
	if got := sendStep(server, "checkpoint.show", querySession).Body.String(); !strings.Contains(got, strings.Repeat(`\u0026`, 1<<20-len(prefix)-2)) {
		t.Fatal("escaped source did not survive RPC readback")
	}
}
