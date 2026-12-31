package rpc_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func snapshotCall(handler http.Handler, db *sql.DB, iteration int, method, params string) (*httptest.ResponseRecorder, string) {
	request := stepRequest(method, params)
	transaction := "unavailable"
	transactionStart := "unavailable"
	var phases strings.Builder
	ctx := store.WithQueryObserver(request.Context(), func(operation, class string, started time.Time, elapsed time.Duration) {
		switch operation {
		case "begin":
			transactionStart = started.UTC().Format(time.RFC3339Nano)
			transaction = "failed"
			if class == "ok" {
				transaction = "acquired"
			}
		case "transition":
			switch method {
			case "plan.import":
				operation = "import"
			case "plan.approve":
				operation = "approval"
			}
		}
		fmt.Fprintf(&phases, " operation=%s class=%s elapsed=%s", operation, class, elapsed)
	})
	reply := httptest.NewRecorder()
	before := db.Stats()
	start := time.Now()
	handler.ServeHTTP(reply, request.WithContext(ctx))
	elapsed := time.Since(start)
	after := db.Stats()
	// Pool counters include concurrent calls. They do not measure SQLite lock waits.
	return reply, fmt.Sprintf("iteration=%d method=%s started_at=%s elapsed=%s pool_waits=%d pool_wait=%s transaction=%s transaction_start=%s%s",
		iteration, method, start.UTC().Format(time.RFC3339Nano), elapsed, after.WaitCount-before.WaitCount, after.WaitDuration-before.WaitDuration, transaction, transactionStart, phases.String())
}

func TestQuerySnapshotDiagnostics(t *testing.T) {
	const fail = " BEGIN SELECT RAISE(ABORT, 'private /missing secret'); END"
	const recordError = "Could not record query"
	for _, tc := range []struct {
		name, method, params, setup, message string
		want                                 []string
	}{
		{"start", "session.status", querySession, "CREATE TRIGGER fail BEFORE INSERT ON command_invocations" + fail, recordError,
			[]string{"transaction=unavailable", "operation=tracking-start class=sqlite-constraint"}},
		{"read", "session.next", querySession, "DROP TABLE plans", "Could not read query",
			[]string{"transaction=acquired", "operation=read class=sqlite-error", "operation=tracking-finish class=ok"}},
		{"import", "plan.import", planThree, "CREATE TRIGGER fail BEFORE INSERT ON plans" + fail, "Could not process plan",
			[]string{"transaction=acquired", "operation=import class=sqlite-constraint", "operation=tracking-finish class=ok"}},
		{"approval", "plan.approve", decisionOne, "CREATE TRIGGER fail BEFORE INSERT ON events" + fail, "Could not process plan",
			[]string{"transaction=acquired", "operation=approval class=sqlite-constraint", "operation=tracking-finish class=ok"}},
		{"finish", "session.status", querySession, "CREATE TRIGGER fail BEFORE UPDATE ON command_invocations" + fail, recordError,
			[]string{"transaction=acquired", "operation=read class=ok", "operation=tracking-finish class=sqlite-constraint"}},
		{"read and finish", "session.next", querySession, "DROP TABLE plans; CREATE TRIGGER fail BEFORE UPDATE ON command_invocations" + fail, recordError,
			[]string{"transaction=acquired", "operation=read class=sqlite-error", "operation=tracking-finish class=sqlite-constraint"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, db := stepServer(t, time.Now)
			if tc.method == "session.next" {
				handler = queryServer(db)
			}
			if tc.method == "plan.approve" {
				if got := sendStep(handler, "plan.import", planThree).Body.String(); !strings.Contains(got, `"approval":"pending"`) {
					t.Fatal("approval setup failed")
				}
			}
			if _, err := db.Exec(tc.setup); err != nil {
				t.Fatal("failure setup failed")
			}
			reply, diagnostic := snapshotCall(handler, db, 7, tc.method, tc.params)
			var body struct{ Error *rpc.Error }
			if reply.Code != http.StatusOK || json.Unmarshal(reply.Body.Bytes(), &body) != nil ||
				body.Error == nil || body.Error.Code != rpc.CodeInternalError || body.Error.Message != tc.message {
				t.Fatalf("unexpected public error for %s", tc.method)
			}
			for _, text := range append(tc.want, "iteration=7", "method="+tc.method, "elapsed=", "pool_waits=0", "pool_wait=0s", "started_at=", "transaction_start=") {
				if !strings.Contains(diagnostic, text) {
					t.Errorf("missing %q in diagnostic %q", text, diagnostic)
				}
			}
			if strings.Contains(diagnostic, "transaction_start=unavailable") != (tc.name == "start") {
				t.Error("unexpected transaction start availability")
			}
			for _, text := range []string{"private", "/missing", "secret", stepSession, credential, "command_invocations", "SQL", "Goal"} {
				if strings.Contains(diagnostic, text) || strings.Contains(reply.Body.String(), text) {
					t.Fatal("sensitive value in diagnostic or response")
				}
			}
		})
	}
}

func TestQuerySnapshotBeginCancellation(t *testing.T) {
	_, db := stepServer(t, time.Now)
	track := store.TrackQuery(db, time.Now)
	var cancel context.CancelFunc
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		Next: store.SessionNext(db),
		TrackQuery: func(ctx context.Context, session, command string, task *int64, actor *string, retrospective bool, started time.Time) (rpc.Invocation, error) {
			invocation, err := track(ctx, session, command, task, actor, retrospective, started)
			cancel()
			return invocation, err
		},
	})
	reply, diagnostic := snapshotCall(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var ctx context.Context
		ctx, cancel = context.WithCancel(r.Context())
		defer cancel()
		handler.ServeHTTP(w, r.WithContext(ctx))
	}), db, 1, "session.next", querySession)
	var body struct{ Error *rpc.Error }
	if reply.Code != http.StatusOK || json.Unmarshal(reply.Body.Bytes(), &body) != nil ||
		body.Error == nil || body.Error.Code != rpc.CodeInternalError || body.Error.Message != "Could not read query" {
		t.Fatal("unexpected public error at transaction start")
	}
	for _, text := range []string{"transaction=failed", "transaction_start=", "operation=begin class=canceled elapsed=", "operation=tracking-finish class=ok"} {
		if !strings.Contains(diagnostic, text) {
			t.Errorf("missing %q in diagnostic %q", text, diagnostic)
		}
	}
	if strings.Contains(diagnostic, "transaction_start=unavailable") {
		t.Error("missing transaction attempt")
	}
}

func snapshotInvocations(ctx context.Context, db *sql.DB) error {
	log, err := store.ReadInvocations(ctx, db, stepSession, nil, nil)
	if err != nil {
		return fmt.Errorf("snapshot invocation lookup failed")
	}
	if len(log.Rows) != 96 {
		return fmt.Errorf("snapshot invocations: got %d, want 96", len(log.Rows))
	}
	var previous int64
	for i, call := range log.Rows {
		if call.ID <= previous || call.Origin != "server" || call.Outcome != "succeeded" ||
			call.Started == "" || call.Finished == "" || call.DurationMS == nil || call.ResponseBytes == nil || *call.ResponseBytes <= 0 {
			return fmt.Errorf("invalid snapshot invocation at position %d", i+1)
		}
		previous = call.ID
	}
	for method, want := range map[string]int{"plan-import": 16, "plan-approve": 16, "session-status": 32, "session-next": 32} {
		if got := log.Work.ByCommand[method]; got != want {
			return fmt.Errorf("snapshot %s invocations: got %d, want %d", method, got, want)
		}
	}
	return nil
}

func TestQuerySnapshotAccounting(t *testing.T) {
	handler, db := stepServer(t, time.Now)
	reply, diagnostic := snapshotCall(handler, db, 1, "session.status", querySession)
	if reply.Code != http.StatusOK || !strings.Contains(reply.Body.String(), `"stage":"import"`) {
		t.Fatal(diagnostic)
	}
	if err := snapshotInvocations(t.Context(), db); err == nil || err.Error() != "snapshot invocations: got 1, want 96" {
		t.Fatal("incomplete command history went undetected")
	}
}

func TestQuerySnapshotReaderConcurrency(t *testing.T) {
	for _, method := range []string{"session.status", "session.next"} {
		t.Run(method, func(t *testing.T) {
			writes, db := stepServer(t, time.Now)
			reads := queryServer(db)
			request := stepRequest(method, querySession)
			var imported *httptest.ResponseRecorder
			var diagnostic string
			// Pause after BeginTx and before the first SELECT. The import must
			// record its invocation and commit while the reader is still open.
			ctx := store.WithQueryObserver(request.Context(), func(operation, class string, _ time.Time, _ time.Duration) {
				if operation == "begin" && class == "ok" {
					imported, diagnostic = snapshotCall(writes, db, 1, "plan.import", planThree)
				}
			})
			reply := httptest.NewRecorder()
			reads.ServeHTTP(reply, request.WithContext(ctx))
			if imported == nil {
				t.Fatal("reader never opened its transaction")
			}
			var write struct{ Result rpc.PlanRevision }
			if imported.Code != http.StatusOK || json.Unmarshal(imported.Body.Bytes(), &write) != nil ||
				write.Result.Revision != 1 || write.Result.Approval != "pending" {
				t.Fatal(diagnostic)
			}
			var read struct {
				Result struct {
					rpc.SessionNext
					Workflow rpc.Workflow
				}
			}
			if reply.Code != http.StatusOK || json.Unmarshal(reply.Body.Bytes(), &read) != nil {
				t.Fatal("invalid snapshot response")
			}
			revision, approval, action := read.Result.Revision, read.Result.Approval, read.Result.Action
			if method == "session.status" {
				w := read.Result.Workflow
				revision, approval, action = w.Revision, w.Approval, w.Stage
			}
			if revision == nil || *revision != 1 || approval == nil || *approval != "pending" || action != "approve" {
				t.Fatal("reader missed the import before its first SELECT")
			}
			t.Log(diagnostic)
		})
	}
}
