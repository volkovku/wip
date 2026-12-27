package store_test

import (
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestReadInvocations(t *testing.T) {
	isolate(t, t.TempDir())
	db := openStore(t)
	addSession(t, db, session)
	addSession(t, db, otherSession)
	exec(t, db, insertInvocation, session, "task-start", "Ada", 3, nil, start, start, 0, "server", "failed", "busy", 40, false, false)
	exec(t, db, insertInvocation, otherSession, "task-show", nil, 3, nil, start, start, 50, "server", "succeeded", nil, 20, false, false)
	exec(t, db, insertInvocation, session, "task-start", "Ada", 3, nil, start, start, 1, "server", "succeeded", nil, 30, false, false)
	exec(t, db, insertInvocation, session, "session-history", nil, 3, nil, start, start, 2, "server", "succeeded", nil, 50, true, true)
	exec(t, db, insertInvocation, session, "task-show", nil, 3, nil, start, start, 5, "client", "rejected", "invalid_input", nil, false, false)
	exec(t, db, insertInvocation, session, "session-status", nil, nil, nil, start, start+1, nil, "server", "interrupted", nil, nil, false, false)
	exec(t, db, insertInvocation, session, "session-status", nil, nil, nil, start, nil, nil, "server", "running", nil, nil, false, false)
	exec(t, db, insertInvocation, session, "task-show", nil, 3, nil, start, start, 6, "server", "succeeded", nil, 10, false, true)
	log, err := store.ReadInvocations(t.Context(), db, session, nil, nil)
	if err != nil || len(log.Rows) != 7 || log.Work.Count != 5 || log.Work.ServerMS != 1 || log.Work.ClientMS != 5 || log.Work.ResponseBytes != 70 || log.Work.ByCommand["task-start"] != 2 || log.Work.ByOutcome["running"] != 1 || log.Other.Count != 2 || log.Other.ServerMS != 8 || log.Other.ResponseBytes != 60 {
		t.Fatalf("all calls: %+v, %v", log, err)
	}
	if log.Rows[0].DurationMS == nil || *log.Rows[0].DurationMS != 0 || log.Rows[3].ResponseBytes != nil || log.Rows[5].DurationMS != nil || log.Rows[5].Finished != "" || log.Rows[0].ErrorCode != "busy" {
		t.Fatal("unknown measurements or errors")
	}
	task, before := int64(3), int64(5)
	log, err = store.ReadInvocations(t.Context(), db, session, &task, &before)
	if err != nil || len(log.Rows) != 3 || log.Rows[0].ID != 1 || log.Rows[1].ID != 3 || log.Rows[2].ID != 4 || log.Work.Count != 2 || log.Work.ResponseBytes != 70 || log.Work.ClientMS != 0 || log.Other.Count != 1 {
		t.Fatalf("filtered: %+v, %v", log, err)
	}
	if _, err := store.ReadInvocations(t.Context(), db, "missing", nil, nil); err != rpc.ErrSessionNotFound {
		t.Fatal(err)
	}
}

func TestRecoverInvocations(t *testing.T) {
	isolate(t, t.TempDir())
	db := openStore(t)
	addSession(t, db, session)
	addSession(t, db, otherSession)
	start := time.UnixMicro(start)
	track := store.TrackQuery(db, time.Now)
	first, err := track(t.Context(), session, "task-show", nil, nil, false, start)
	if err != nil {
		t.Fatal(err)
	}
	other, err := track(t.Context(), otherSession, "session-status", nil, nil, false, start)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Finish(t.Context(), nil, 12); err != nil {
		t.Fatal(err)
	}
	closeStore(t, db)
	before := time.Now().UnixMicro()
	db = openStore(t)
	after := time.Now().UnixMicro()
	retry, err := store.TrackQuery(db, time.Now)(t.Context(), session, "task-show", nil, nil, false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := retry.Finish(t.Context(), nil, 42); err != nil {
		t.Fatal(err)
	}
	log, err := store.ReadInvocations(t.Context(), db, session, nil, nil)
	if err != nil || len(log.Rows) != 2 {
		t.Fatal(log, err)
	}
	row := log.Rows[0]
	end, err := time.Parse(time.RFC3339Nano, row.Finished)
	if err != nil || end.UnixMicro() < before || end.UnixMicro() > after || row.Outcome != "interrupted" || row.ID != first.ID || row.DurationMS != nil || row.ResponseBytes != nil || row.Started != start.UTC().Format(time.RFC3339Nano) || log.Rows[1].ID != retry.ID || retry.ID <= other.ID || log.Rows[1].Outcome != "succeeded" {
		t.Fatal(log, err)
	}
	log, err = store.ReadInvocations(t.Context(), db, otherSession, nil, nil)
	if err != nil || len(log.Rows) != 1 || log.Rows[0].Outcome != "succeeded" || log.Work.ResponseBytes != 12 {
		t.Fatal(log, err)
	}
}
