package rpc_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestSessionRPCBoundaries(t *testing.T) {
	t.Parallel()
	db, err := store.OpenIn(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{Start: store.StartSession(db), Status: store.SessionStatus(db)})
	send := func(project, issue string) *httptest.ResponseRecorder {
		data, err := json.Marshal(rpc.StartParams{ProjectID: project, Issue: rpc.Issue{Kind: "file", Value: issue}, Branch: "main", WorkingTree: "/missing"})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, signed(`{"jsonrpc":"2.0","id":9,"method":"session.start","params":`+string(data)+`}`))
		return rec
	}
	const max = 1 << 20
	const cap = 8 << 20
	value := "./missing" + strings.Repeat("x", max-len("./missing"))
	if rec := send("ader", value); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"session_id":`) {
		t.Fatalf("boundary: %d %q", rec.Code, rec.Body.String())
	}
	for _, tc := range []struct{ project, value string }{
		{"ader", value + "x"},
		{strings.Repeat("\x01", (cap-256)/6), "x"},
	} {
		rec := send(tc.project, tc.value)
		if rec.Code != 200 || !hasErrorCode(rec.Body.String(), rpc.CodeInvalidParams) {
			t.Errorf("invalid size: %d, %d response bytes", rec.Code, rec.Body.Len())
		}
	}
	var stored string
	if err := db.QueryRow("SELECT issue_value FROM sessions WHERE issue_kind='file'").Scan(&stored); err != nil || stored != value {
		t.Errorf("stored %d bytes: %v", len(stored), err)
	}
	for _, table := range []string{"projects", "sessions", "command_invocations", "events"} {
		var n int
		if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s count %d: %v", table, n, err)
		}
	}
	req := signed(strings.Repeat(" ", cap+1))
	req.ContentLength = -1
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("stream overflow status %d", rec.Code)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(http.StatusBadRequest) }))
	defer server.Close()
	_, err = rpc.StartSession(t.Context(), server.URL+"/rpc", credential, rpc.StartParams{ProjectID: strings.Repeat("\x01", cap/6), Issue: rpc.Issue{Kind: "prompt", Value: "hello"}, Branch: "main", WorkingTree: "/missing"})
	if err == nil || !strings.Contains(err.Error(), "8 MiB") || calls.Load() != 0 {
		t.Errorf("oversize request: %v, calls %d", err, calls.Load())
	}
}

func TestResponseSizeAndMutation(t *testing.T) {
	t.Parallel()
	db, err := store.OpenIn(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var stops int
	handler := rpc.Handler(endpoint, credential, func() { stops++ }, rpc.SessionMethods{Start: store.StartSession(db)})
	const limit = 8 << 20
	project := strings.Repeat("&", 128)
	params := `{"project_id":"` + project + `","issue":{"kind":"prompt","value":"hello"},"branch":"main","working_tree":"/a"}`
	send := func(method, params string, size int) *httptest.ResponseRecorder {
		left := `{"jsonrpc":"2.0","id":"`
		right := `","method":"` + method + `","params":` + params + `}`
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, signed(left+strings.Repeat("i", size-len(left)-len(right))+right))
		return rec
	}
	for _, tc := range []struct{ method, params string }{{"server.stop", "{}"}, {"session.start", params}} {
		rec := send(tc.method, tc.params, limit)
		if rec.Code != http.StatusRequestEntityTooLarge || stops != 0 {
			t.Errorf("%s: status %d, stops %d", tc.method, rec.Code, stops)
		}
		state := send("server.state", "{}", 128)
		if state.Code != http.StatusOK || !strings.Contains(state.Body.String(), `"state":"running"`) {
			t.Errorf("after %s: %d %q", tc.method, state.Code, state.Body.String())
		}
	}
	for _, table := range []string{"projects", "sessions", "command_invocations", "events"} {
		var n int
		if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s count %d: %v", table, n, err)
		}
	}
	const suffix = `","result":{"session_id":"51a935b3-1f24-4832-92e4-712ce2504917","project_id":"`
	resultEnd := suffix + strings.Repeat(`\u0026`, 128) + `"}}` + "\n"
	requestEnd := `","method":"session.start","params":` + params + `}`
	rec := send("session.start", params, limit-len(resultEnd)+len(requestEnd))
	if rec.Code != http.StatusOK || rec.Body.Len() != limit || !strings.HasSuffix(rec.Body.String(), strings.Repeat(`\u0026`, 128)+`"}}`+"\n") {
		t.Fatalf("fitting response: status %d, size %d", rec.Code, rec.Body.Len())
	}
}

func TestStatusActivityLimit(t *testing.T) {
	// The complete legacy response must fit the real two-second HTTP deadline.
	// Keep this test out of the parallel wave to limit contention.
	db, err := store.OpenIn(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{Start: store.StartSession(db), Status: store.SessionStatus(db)})
	const id = "51a935b3-1f24-4832-92e4-712ce2504917"
	const limit = 8 << 20
	const body = `{"jsonrpc":"2.0","id":"` + id + `","result":{"session_id":"` + id + `","project_id":"ader","goal":"goal","state":"open","branch":"","working_tree":"/tree","started_at":"2026-01-01T00:00:00.123456Z","finished_at":null,"issue":{"kind":"prompt","value":"goal"}}}` + "\n"
	branch := strings.Repeat("x", limit-len(body))
	if _, err := db.Exec(`INSERT INTO projects VALUES ('ader');
 INSERT INTO sessions VALUES (?,'ader','prompt','goal',?,'/tree',1767225600123456,NULL,1767225600123456)`, id, "main"); err != nil {
		t.Fatal(err)
	}
	send := func(method, params string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, signed(`{"jsonrpc":"2.0","method":"`+method+`","id":"`+id+`","params":`+params+`}`))
		return rec
	}
	read := func() *httptest.ResponseRecorder { return send("session.status", `{"session_id":"`+id+`"}`) }
	const expected = limit + 49 + len(`,"workflow":{"revision":null,"approval":null,"stage":"import","completed":0,"total":0,"blocked":0,"reason":"Import a plan","latest_reports":[]}`)
	// Exercise the live store and the authenticated HTTP client together
	// before loading the legacy row at the exact public response limit.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = endpoint[len("http://") : len(endpoint)-len("/rpc")]
		handler.ServeHTTP(w, r)
	}))
	defer server.Close()
	if status, err := rpc.GetSessionStatus(t.Context(), server.URL+"/rpc", credential, id); err != nil || status.Branch != "main" {
		t.Fatalf("read live row: %v", err)
	}
	if _, err := db.Exec("UPDATE sessions SET branch=?", branch); err != nil {
		t.Fatal(err)
	}
	legacy := read()
	if legacy.Code != 200 || legacy.Body.Len() != expected {
		t.Fatalf("legacy status %d, bytes %d", legacy.Code, legacy.Body.Len())
	}

	statusURL := server.URL
	if raceEnabled {
		// Replay the handler's exact reply with the client request ID. This
		// keeps the client's real deadline independent of race instrumentation
		// on SQLite and response serialization.
		replay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			var request struct {
				ID, Method string
				Params     struct {
					SessionID string `json:"session_id"`
				}
			}
			if err != nil || json.Unmarshal(body, &request) != nil || request.Method != "session.status" ||
				request.Params.SessionID != id || len(request.ID) != len(id) ||
				r.Header.Get("Authorization") != signed(string(body)).Header.Get("Authorization") {
				t.Error("invalid legacy status request")
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", legacy.Header().Get("Content-Type"))
			w.Write(bytes.Replace(legacy.Body.Bytes(), []byte(id), []byte(request.ID), 1))
		}))
		defer replay.Close()
		statusURL = replay.URL
	}
	if status, err := rpc.GetSessionStatus(t.Context(), statusURL+"/rpc", credential, id); err != nil || status.Branch != branch {
		t.Fatalf("read legacy row: %v", err)
	}
	if _, err := db.Exec("UPDATE sessions SET branch=branch||'x'"); err != nil {
		t.Fatal(err)
	}
	if rec := read(); rec.Code != 413 {
		t.Errorf("overflow %d", rec.Code)
	}
	for extra := range 2 {
		rec := send("session.start", `{"project_id":"ader","issue":{"kind":"prompt","value":"goal"},"branch":"`+branch+strings.Repeat("x", extra)+`","working_tree":"/tree"}`)
		if rec.Code != 200 || hasErrorCode(rec.Body.String(), rpc.CodeInvalidParams) != (extra == 1) {
			t.Errorf("creation extra %d, %d %q", extra, rec.Code, rec.Body.String())
		}
	}
}
