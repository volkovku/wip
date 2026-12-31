package store_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestUsageUpgrade(t *testing.T) {
	path := isolate(t, t.TempDir())
	db := oldStore(t, path, 19)
	addSession(t, db, session)
	exec(t, db, `CREATE TRIGGER fail_usage_upgrade BEFORE INSERT ON goose_db_version
 WHEN NEW.version_id=21 BEGIN SELECT RAISE(ABORT,'usage upgrade failure'); END`)
	closeStore(t, db)
	if failed, err := store.Open(t.Context()); failed != nil || err == nil || !strings.Contains(err.Error(), "usage upgrade failure") {
		t.Fatal(err)
	}
	db = independentDB(t, path)
	scalar(t, db, 19, "SELECT max(version_id) FROM goose_db_version")
	exec(t, db, "DROP TRIGGER fail_usage_upgrade")
	closeStore(t, db)
	db = openStore(t)
	scalar(t, db, 22, "SELECT max(version_id) FROM goose_db_version")
	preview, err := store.SessionDeletion(t.Context(), db, session, "")
	if err != nil || preview.ProjectID == "" {
		t.Fatal(preview, err)
	}
}

func TestUsageRecordLimit(t *testing.T) {
	isolate(t, t.TempDir())
	db := openStore(t)
	addSession(t, db, session)
	exec(t, db, "INSERT INTO plans VALUES (?,1,?)", session, `{"Goal":"Read","Tasks":[]}`)
	exec(t, db, insertInvocation, session, "plan-import", nil, nil, nil, start, start, 0, "server", "succeeded", nil, 30, false, false)
	exec(t, db, "INSERT INTO events(session_id,invocation_id,recorded_at,kind,revision) VALUES (?,1,?,'plan-imported',1)", session, start)
	// MAX(ordinal) determines the next record. Seed the last position directly.
	exec(t, db, `INSERT INTO usage_samples(session_id,ordinal,revision,actor,worker_id,sample_id,observed_at,stage,reason)
 VALUES (?,999999,1,'tdd','worker-a','prior',0,'unclassified','missing_counters')`, session)
	write := store.AddUsage(db, time.Now)
	report := rpc.UsageReport{Actor: "tdd", WorkerID: "worker-a", SampleID: "last", Revision: 1, ObservedAt: "2026-01-02T10:00:00Z", Stage: "unclassified", Reason: "excluded_worker"}
	add := func() (rpc.UsageReceipt, error) {
		raw, err := write(t.Context(), rpc.UsageParams{SessionID: session, Report: report}, time.Now(), []byte("9"))
		var receipt rpc.UsageReceipt
		if err == nil {
			err = json.Unmarshal(raw, &receipt)
		}
		return receipt, err
	}
	checkRows := func() {
		t.Helper()
		scalar(t, db, 2, "SELECT count(*) FROM usage_samples WHERE session_id=?", session)
		scalar(t, db, 999999, "SELECT ordinal FROM usage_samples WHERE session_id=? AND sample_id='prior'", session)
		scalar(t, db, 1000000, "SELECT ordinal FROM usage_samples WHERE session_id=? AND sample_id='last'", session)
	}
	if receipt, err := add(); err != nil || receipt.Replayed {
		t.Fatal(receipt, err)
	}
	checkRows()
	if receipt, err := add(); err != nil || !receipt.Replayed {
		t.Fatal(receipt, err)
	}
	checkRows()
	report.SampleID = "overflow"
	if _, err := add(); err != rpc.ErrUsageLimit {
		t.Fatal(err)
	}
	checkRows()
}
