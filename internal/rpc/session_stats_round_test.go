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

func TestSessionStatsTestingRoundClock(t *testing.T) {
	origin := time.UnixMicro(stepEpoch).Add(11 * time.Hour)
	at := origin
	now := func() time.Time { return at }
	server, db := testingRPC(t, now, t.TempDir())
	reports := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		Stats: store.SessionStats(db, now), RecordCheckBatch: store.RecordCheckBatch(db, now),
		TrackQuery: store.TrackQuery(db, now),
	})
	expectDoneCall(t, server, "checkpoint.set", checkpointB, `"event_id":`)
	start := func() int64 {
		t.Helper()
		var result struct{ Result rpc.StepStartResult }
		raw := expectDoneCall(t, server, "step.start", testingStart, `"task_id":5`)
		if err := json.Unmarshal([]byte(raw), &result); err != nil {
			t.Fatal(err)
		}
		return result.Result.StepID
	}
	finish := func(step int64, outcome string) {
		t.Helper()
		expectDoneCall(t, server, "step.finish", fmt.Sprintf(`{"session_id":"%s","step_id":%d,"outcome":%q}`, stepSession, step, outcome), `"task_id":5`)
	}
	read := func() rpc.SessionStats {
		t.Helper()
		var result struct{ Result rpc.SessionStats }
		raw := expectDoneCall(t, reports, "session.stats", querySession, `"active_us":`)
		if err := json.Unmarshal([]byte(raw), &result); err != nil {
			t.Fatal(err)
		}
		return result.Result
	}
	first := start()
	at = origin.Add(40 * time.Second)
	finish(first, "failed")
	at = origin.Add(60 * time.Second)
	retry := start()
	at = origin.Add(80 * time.Second)
	check := `{"reporter":"tdd","name":"Build","outcome":"passed","started_at":"2026-01-01T11:01:10Z","finished_at":"2026-01-01T11:01:20Z"}`
	batch := fmt.Sprintf(`{"session_id":"%s","report":{"key":"round","revision":1,"source_revision":"base","source_digest":"B","testing_step_id":%d,"reports":[%s,%s]}}`, stepSession, retry, check, strings.Replace(check, "Build", "Browser", 1))
	expectDoneCall(t, reports, "check.batch", batch, `"items":`)
	expectDoneCall(t, reports, "check.batch", batch, `"items":`)
	at = origin.Add(110 * time.Second)
	finish(retry, "succeeded")
	stats := read()
	if stats.ActiveUS == nil || *stats.ActiveUS != 91000000 || stats.Stages[2].ElapsedUS != 91000000 || stats.Usage != nil {
		t.Fatal(stats)
	}
	var failed, succeeded rpc.StatsDetail
	var linked int
	for _, detail := range stats.Details {
		if detail.Kind == "step-started" && detail.StepID == first {
			failed = detail
		}
		if detail.Kind == "step-started" && detail.StepID == retry {
			succeeded = detail
		}
		if detail.TestingStepID == retry {
			linked++
			if detail.ElapsedUS == nil || *detail.ElapsedUS != 10000000 || detail.RegistrationID != succeeded.RegistrationID {
				t.Fatal(detail)
			}
		}
	}
	if linked != 2 || failed.ElapsedUS == nil || *failed.ElapsedUS != 40000000 || succeeded.ElapsedUS == nil || *succeeded.ElapsedUS != 50000000 || succeeded.RetryOf != failed.EventID {
		t.Fatal(failed, succeeded, linked)
	}
	zero := `{"actor":"tdd","worker_id":"worker","sample_id":"zero","revision":1,"task_id":5,"observed_at":"2026-01-01T11:01:50Z","input_tokens":0,"cached_input_tokens":0,"output_tokens":0}`
	expectDoneCall(t, server, "usage.add", usageParams(zero), `"replayed":false`)
	if got := read(); got.Usage == nil || got.Usage.Totals.Requests != 1 || got.Usage.Totals.Cached == nil || *got.Usage.Totals.Cached != 0 || got.Usage.Totals.Share != nil || *got.ActiveUS != *stats.ActiveUS {
		t.Fatal(got)
	}
}
