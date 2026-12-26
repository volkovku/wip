package rpc_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestSessionStartAdmission(t *testing.T) {
	const params = `{"project_id":"ader","issue":{"kind":"prompt","value":"Preserve link selection across resize"},"branch":"issue/link-navigation","working_tree":"/src/ader-links"}`
	const result = `{"session_id":"51a935b3-1f24-4832-92e4-712ce2504917","project_id":"ader"}`
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{Start: func(_ context.Context, p rpc.StartParams, _ time.Time) (json.RawMessage, error) {
		if p.ProjectID != "ader" || p.Issue.Kind != "prompt" || p.Issue.Value != "Preserve link selection across resize" || p.Branch != "issue/link-navigation" || p.WorkingTree != "/src/ader-links" {
			t.Errorf("wrong params: %+v", p)
		}
		if calls.Add(1) == 2 {
			close(entered)
			<-release
		}
		return json.RawMessage(result), nil
	}})
	send := func(id string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, signed(`{"jsonrpc":"2.0","id":`+id+`,"method":"session.start","params":`+params+`}`))
		return rec
	}
	check := func(rec *httptest.ResponseRecorder, id string) {
		t.Helper()
		if rec.Code != http.StatusOK || rec.Body.String() != `{"jsonrpc":"2.0","id":`+id+`,"result":`+result+`}`+"\n" {
			t.Fatalf("status %d, body %q", rec.Code, rec.Body.String())
		}
	}
	check(send("1"), "1")
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- send(`"active"`) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("start was never admitted")
	}
	stopped := httptest.NewRecorder()
	handler.ServeHTTP(stopped, signed(stop))
	late := send(`"late"`)
	close(release)
	if stopped.Code != http.StatusOK || late.Code != http.StatusServiceUnavailable || calls.Load() != 2 {
		t.Fatalf("stop %d, late %d, calls %d", stopped.Code, late.Code, calls.Load())
	}
	check(<-done, `"active"`)
}

func TestSessionStartValidationAndHistory(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	xdg.Reload()
	t.Cleanup(xdg.Reload)
	db, err := store.Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{Start: store.StartSession(db)})
	const params = `{"project_id":"ader","issue":{"kind":"prompt","value":"hello"},"branch":"main","working_tree":"/a"}`
	send := func(p string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, signed(`{"jsonrpc":"2.0","id":1,"method":"session.start","params":`+p+`}`))
		return rec
	}
	counts := func(projects, sessions int) {
		t.Helper()
		for table, want := range map[string]int{"projects": projects, "sessions": sessions, "events": sessions, "command_invocations": sessions} {
			var n int
			if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil || n != want {
				t.Errorf("%s count %d, want %d, error %v", table, n, want, err)
			}
		}
	}
	for _, modify := range []func(*http.Request){func(r *http.Request) { r.Header.Del("Authorization") }, func(r *http.Request) { r.Header.Set("Origin", endpoint) }} {
		req := signed(`{"jsonrpc":"2.0","id":1,"method":"session.start","params":` + params + `}`)
		modify(req)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != 401 && rec.Code != 403 {
			t.Errorf("status %d", rec.Code)
		}
	}
	for _, invalid := range []string{
		`{}`, `null`, `[]`,
		strings.Replace(params, `"project_id":"ader",`, "", 1),
		strings.Replace(params, `"ader"`, `" \t "`, 1),
		strings.Replace(params, `"ader"`, `null`, 1),
		strings.Replace(params, `"ader"`, `"\u0000ader"`, 1),
		strings.Replace(params, `"ader"`, `"   \u0000ader"`, 1),
		strings.Replace(params, `"ader"`, `1`, 1),
		strings.Replace(params, `"ader"`, `"ader","project_id":"other"`, 1),
		strings.Replace(params, `"main"`, `" "`, 1),
		strings.Replace(params, `"/a"`, `false`, 1),
		strings.Replace(params, `"hello"`, `"\ud800"`, 1),
		strings.Replace(params, `"hello"`, `"\n"`, 1),
		strings.Replace(params, `"hello"`, `"hello","value":"other"`, 1),
		strings.Replace(params, `"prompt"`, `"bad"`, 1),
		strings.Replace(params, `"prompt"`, `"prompt","extra":false`, 1),
		strings.Replace(params, `"main"`, `"main","extra":false`, 1),
	} {
		rec := send(invalid)
		if rec.Code != 200 || !hasErrorCode(rec.Body.String(), rpc.CodeInvalidParams) {
			t.Errorf("params %q: %s", invalid, rec.Body.String())
		}
	}
	counts(0, 0)
	if _, err := db.Exec(`CREATE TRIGGER reject_event BEFORE INSERT ON events BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	if got := send(params).Body.String(); !hasErrorCode(got, rpc.CodeInternalError) {
		t.Errorf("event failure: %s", got)
	}
	counts(0, 0)
	if _, err := db.Exec("DROP TRIGGER reject_event"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for _, p := range []string{params, strings.Replace(params, `"/a"`, `"/b"`, 1)} {
		wg.Go(func() {
			if got := send(p).Body.String(); !strings.Contains(got, `"session_id":`) {
				t.Errorf("start %s", got)
			}
		})
	}
	wg.Wait()
	if got := send(strings.Replace(params, `"ader"`, `" ader "`, 1)).Body.String(); !strings.Contains(got, `"project_id":" ader "`) {
		t.Errorf("start %s", got)
	}
	counts(2, 3)
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sessions s JOIN command_invocations i USING(session_id) JOIN events e USING(session_id,invocation_id)
WHERE s.branch='main' AND s.working_tree IN ('/a','/b') AND s.issue_value='hello'
AND i.started_at<=s.started_at AND s.started_at=e.recorded_at AND i.finished_at>=e.recorded_at
AND i.duration_ms>=0 AND i.command='session-start' AND i.origin='server' AND i.outcome='succeeded'
AND i.actor_id IS NULL AND i.error_code IS NULL AND i.response_bytes=69+length(s.project_id)
AND e.kind='session-started'`).Scan(&n); err != nil || n != 3 {
		t.Errorf("linked entries %d: %v", n, err)
	}
}

func TestSessionStartProjectNUL(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	xdg.Reload()
	t.Cleanup(xdg.Reload)
	db, err := store.Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{Start: store.StartSession(db)})
	for _, project := range []string{" ader\x00extra ", "\t\x00ader"} {
		encoded, err := json.Marshal(project)
		if err != nil {
			t.Fatal(err)
		}
		body := `{"jsonrpc":"2.0","id":9,"method":"session.start","params":{"project_id":` + string(encoded) + `,"issue":{"kind":"prompt","value":"hello"},"branch":"main","working_tree":"/a"}}`
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, signed(body))
		var reply struct{ Result rpc.StartResult }
		if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil || reply.Result.ProjectID != project {
			t.Errorf("valid project: %q, %v", rec.Body.String(), err)
		}
		var stored string
		if err := db.QueryRow("SELECT project_id FROM sessions WHERE session_id=?", reply.Result.SessionID).Scan(&stored); err != nil || stored != project {
			t.Errorf("stored project %q: %v", stored, err)
		}
	}
}
