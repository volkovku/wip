package rpc_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestCheckpointPatchWriters(t *testing.T) {
	t.Parallel()
	initial, db := stepServer(t, time.Now)
	expectDoneCall(t, initial, "plan.import", planThree, `"revision":1`)
	expectDoneCall(t, initial, "plan.approve", `{"session_id":"`+stepSession+`","revision":1}`, `"approved"`)
	server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{SetCheckpoint: store.SetCheckpoint(db, time.Now), PatchCheckpoint: store.PatchCheckpoint(db, time.Now), ShowCheckpoint: store.ShowCheckpoint(db), TrackQuery: store.TrackQuery(db, time.Now)})
	read := func() rpc.CheckpointResult {
		t.Helper()
		var got struct{ Result rpc.CheckpointResult }
		if err := json.Unmarshal(sendStep(server, "checkpoint.show", querySession).Body.Bytes(), &got); err != nil || got.Result.Report == nil {
			t.Fatal(err)
		}
		return got.Result
	}
	expectDoneCall(t, server, "checkpoint.set", checkpointB, `"event_id":`)
	first := read().EventID
	patch := func(event int64, fields string) string {
		params := fmt.Sprintf(`{"session_id":"%s","report":{"revision":1,"if_event_id":%d,"reporter":"Ada",%s}}`, stepSession, event, fields)
		return sendStep(server, "checkpoint.patch", params).Body.String()
	}
	replies := make(chan string, 2)
	for _, ref := range []string{"one", "two"} {
		go func() { replies <- patch(first, `"append_check_refs":["`+ref+`"]`) }()
	}
	a, b := <-replies, <-replies
	if hasErrorCode(a, rpc.CodeStaleCheckpoint) == hasErrorCode(b, rpc.CodeStaleCheckpoint) || strings.Count(a+b, `"event_id":`) != 1 {
		t.Fatal(a, b)
	}
	winner := read()
	missing := "one"
	if winner.Report.CheckRefs[0] == "one" {
		missing = "two"
	}
	if got := patch(winner.EventID, `"append_check_refs":["`+missing+`"]`); !strings.Contains(got, `"event_id":`) {
		t.Fatal(got)
	}
	next := read()
	if len(next.Report.CheckRefs) != 2 || next.Report.CheckRefs[1] != missing {
		t.Fatal(next)
	}
	if _, err := db.Exec(`CREATE TRIGGER reject_patch BEFORE INSERT ON checkpoints BEGIN SELECT RAISE(ABORT,"failure"); END`); err != nil {
		t.Fatal(err)
	}
	if !hasErrorCode(patch(next.EventID, `"next_action":"rollback"`), rpc.CodeInternalError) || read().EventID != next.EventID {
		t.Fatal("interrupted write changed checkpoint")
	}
	if _, err := db.Exec("DROP TRIGGER reject_patch"); err != nil {
		t.Fatal(err)
	}
	prefix := fmt.Sprintf(`{"reporter":"Ada","revision":1,"if_event_id":%d,"base_commit":"base","initial_snapshot":"/missing","verified_snapshot":"/missing/B","verified_digest":"B","check_refs":["%s","%s"],"environment":{},"next_action":"`, next.EventID, next.Report.CheckRefs[0], missing)
	action := "界<&" + strings.Repeat("x", 1<<20-len(prefix)-len("界")-12-2)
	if !hasErrorCode(patch(next.EventID, `"next_action":"`+action+`x"`), rpc.CodeInvalidParams) {
		t.Fatal("oversized result")
	}
	if got := patch(next.EventID, `"next_action":"`+action+`"`); !strings.Contains(got, `"event_id":`) {
		t.Fatal(got)
	}
	if read().Report.NextAction != action {
		t.Fatal("exact limit")
	}
}
