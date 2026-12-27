package rpc_test

import (
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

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
