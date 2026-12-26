package rpc_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/adrg/xdg"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestSessionRPCBoundaries(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	xdg.Reload()
	t.Cleanup(xdg.Reload)
	db, err := store.Open(t.Context())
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
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"code":-32602`) {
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
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	xdg.Reload()
	t.Cleanup(xdg.Reload)
	db, err := store.Open(t.Context())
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
