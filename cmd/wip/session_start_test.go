package main_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/volkovku/wip/internal/rpc"
)

func sessionServer(t *testing.T) (func(...string) *exec.Cmd, *sql.DB) {
	t.Helper()
	cmd, db, _ := sessionServerWithScope(t)
	return cmd, db
}

func sessionServerWithScope(t *testing.T) (func(...string) *exec.Cmd, *sql.DB, string) {
	t.Helper()
	home, binary, scope := isolated(t)
	data := filepath.Join(home, "data")
	cmd := func(args ...string) *exec.Cmd { return command(t, binary, home, data, args...) }
	output(t, cmd("server-start"))
	db, err := sql.Open("sqlite", "file:"+filepath.Join(data, "wip", "wip.db")+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return cmd, db, scope
}

func TestSessionStartPrompt(t *testing.T) {
	t.Parallel()
	cmd, db := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	args := []string{"session-start", "--project-id", "ader", "--issue", "Preserve link selection across resize", "--branch", "issue/link-navigation", "--working-tree", "/src/ader-links"}
	before := time.Now().UnixMicro()
	first := run(args...)
	second := run(append(args, "--json")...)
	after := time.Now().UnixMicro()
	run("server-stop")

	rows, err := db.Query(`SELECT s.session_id, s.started_at, e.recorded_at, i.started_at, i.finished_at, i.duration_ms, i.response_bytes
FROM sessions s JOIN projects p USING(project_id)
JOIN command_invocations i USING(session_id)
JOIN events e USING(session_id, invocation_id)
WHERE p.project_id='ader' AND s.issue_kind='prompt' AND s.issue_value='Preserve link selection across resize'
AND s.branch='issue/link-navigation' AND s.working_tree='/src/ader-links' AND s.finished_at IS NULL
AND e.kind='session-started' AND i.command='session-start' AND i.outcome='succeeded' AND i.origin='server'
ORDER BY i.invocation_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		var started, event, invoked, finished, duration, size int64
		if err := rows.Scan(&id, &started, &event, &invoked, &finished, &duration, &size); err != nil {
			t.Fatal(err)
		}
		parsed, err := uuid.Parse(id)
		if err != nil || parsed.String() != id || started < before || started > event || event > after || invoked < before || invoked > finished || finished > after || duration < 0 || size != int64(len(`{"session_id":"`+id+`","project_id":"ader"}`)) {
			t.Fatalf("invalid session or history for %q", id)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] == ids[1] || first != ids[0]+"\n" || second != `{"session_id":"`+ids[1]+`","project_id":"ader"}`+"\n" {
		t.Fatalf("stored IDs %v, text %q, JSON %q", ids, first, second)
	}
	checkSessionCounts(t, db, 1, 2)
}

func checkSessionCounts(t *testing.T, db *sql.DB, projects, sessions int, reads ...int) {
	t.Helper()
	for table, want := range map[string]int{"projects": projects, "sessions": sessions, "command_invocations": sessions, "events": sessions} {
		if table == "command_invocations" && len(reads) > 0 {
			want += reads[0]
		}
		var n int
		if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil || n != want {
			t.Fatalf("%s: count %d, error %v", table, n, err)
		}
	}
}

func TestSessionStartInvalidUTF8(t *testing.T) {
	t.Parallel()
	cmd, db := sessionServer(t)
	for _, index := range []int{2, 4, 6, 8} {
		args := []string{"session-start", "--project-id", "ader", "--issue", "prompt", "--branch", "main", "--working-tree", "/missing", "--json"}
		args[index] += "\xff"
		failure(t, cmd(args...), "UTF-8")
		checkSessionCounts(t, db, 0, 0)
	}
	output(t, cmd("server-stop"))
}

func TestSessionStartAliases(t *testing.T) {
	t.Parallel()
	home, binary, scope := testFixture(t)
	const key = "test-key"
	const id = "51a935b3-1f24-4832-92e4-712ce2504917"
	var calls atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write(body)
		var req struct {
			ID, Params json.RawMessage
			Method     string
		}
		if err != nil || r.Header.Get("Authorization") != fmt.Sprintf("Wip %x", mac.Sum(nil)) || json.Unmarshal(body, &req) != nil {
			t.Error("invalid signed request")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "server.state":
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"state":"running","endpoint":"%s/rpc"}}`, req.ID, server.URL)
		case "session.start":
			if string(req.Params) != `{"project_id":" ader ","issue":{"kind":"prompt","value":" prompt "},"branch":" feature ","working_tree":" /missing "}` {
				t.Errorf("params %s", req.Params)
			}
			switch calls.Add(1) {
			case 1, 2:
				fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"session_id":"%s","project_id":" ader "}}`, req.ID, id)
			case 3:
				fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"session_id":"%s","project_id":" ader ","extra":true}}`, req.ID, id)
			case 4:
				fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":%d,"message":"Invalid params"}}`, req.ID, rpc.CodeInvalidParams)
			case 5:
				conn, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				conn.Close()
			default:
				t.Error("unexpected retry")
			}
		default:
			t.Errorf("unexpected method %s", req.Method)
		}
	}))
	defer server.Close()
	registerTestOwner(t, home, scope, server.URL, key)
	cmd := func(name string) *exec.Cmd {
		return command(t, binary, home, home+"/data", name, "--project-id", " ader ", "--issue", " prompt ", "--branch", " feature ", "--working-tree", " /missing ", "--json")
	}
	for _, name := range []string{"session-start", "start-session"} {
		if got := output(t, cmd(name)); got != `{"session_id":"`+id+`","project_id":" ader "}`+"\n" {
			t.Fatalf("%s: %q", name, got)
		}
	}
	for _, hint := range []string{"invalid RPC response", "server rejected RPC request", "EOF"} {
		failure(t, cmd("session-start"), hint)
	}
	if calls.Load() != 5 {
		t.Fatalf("calls %d", calls.Load())
	}
}

func registerTestOwner(t *testing.T, home, scope, url, key string) {
	t.Helper()
	path := home + "/runtime/wip/server.json"
	record := []byte(`{"endpoint":"` + url + `/rpc","credential":"` + key + `"}`)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, record, 0600); err != nil {
		t.Fatal(err)
	}
	owner, err := net.Listen("unix", scope)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() { owner.Close(); <-done })
	go func() {
		defer close(done)
		for {
			conn, err := owner.Accept()
			if err != nil {
				return
			}
			fmt.Fprintf(conn, "%x", sha256.Sum256(record))
			conn.Close()
		}
	}()
}
