package store_test

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/adrg/xdg"
	"github.com/pressly/goose/v3"
	"github.com/volkovku/wip/internal/server/store"
)

func isolate(t *testing.T, data string) string {
	t.Helper()
	t.Cleanup(xdg.Reload)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", data)
	xdg.Reload()
	if data == "" {
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "wip", "wip.db")
}

func openStore(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeStore(t, db) })
	return db
}

func closeStore(t *testing.T, db *sql.DB) {
	t.Helper()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

func exec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func scalar[T comparable](t *testing.T, db *sql.DB, want T, query string, args ...any) {
	t.Helper()
	var got T
	if err := db.QueryRowContext(t.Context(), query, args...).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("%s: got %v, want %v", query, got, want)
	}
}

func TestOpen(t *testing.T) {
	for _, name := range []string{"xdg", "home"} {
		t.Run(name, func(t *testing.T) {
			var data string
			if name == "xdg" {
				data = filepath.Join(t.TempDir(), "data ?#%20")
			}
			path := isolate(t, data)
			cwd := t.TempDir()
			t.Chdir(cwd)
			db := openStore(t)
			info, err := os.Stat(filepath.Dir(path))
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm()&0077 != 0 {
				t.Errorf("application directory is public: %v", info.Mode())
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatal(err)
			}
			exec(t, db, "INSERT INTO projects(project_id) VALUES (?)", " ader ")
			closeStore(t, db)
			db = openStore(t)
			scalar(t, db, " ader ", "SELECT project_id FROM projects")
			scalar(t, db, 1, "SELECT count(*) FROM goose_db_version WHERE version_id = 1")
			if files, err := os.ReadDir(cwd); err != nil || len(files) != 0 {
				t.Fatalf("working directory: %v, %v", files, err)
			}
		})
	}
}

func TestOpenUnavailable(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	isolate(t, file)
	cwd := t.TempDir()
	t.Chdir(cwd)
	db, err := store.Open(t.Context())
	if err == nil || db != nil {
		t.Fatalf("expected error and nil pool, got %v, %v", db, err)
	}
	if files, err := os.ReadDir(cwd); err != nil || len(files) != 0 {
		t.Fatalf("working directory: %v, %v", files, err)
	}
}

func TestConnections(t *testing.T) {
	isolate(t, t.TempDir())
	db := openStore(t)
	db.SetMaxIdleConns(0)
	check := func() *sql.Conn {
		conn, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for pragma, want := range map[string]string{"journal_mode": "wal", "busy_timeout": "5000", "foreign_keys": "1"} {
			var got string
			if err := conn.QueryRowContext(t.Context(), "PRAGMA "+pragma).Scan(&got); err != nil || got != want {
				t.Errorf("%s: got %q, want %q (%v)", pragma, got, want, err)
			}
		}
		return conn
	}
	first, second := check(), check()
	defer first.Close()
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	replacement := check()
	defer replacement.Close()
}

func TestCancelledOpen(t *testing.T) {
	isolate(t, t.TempDir())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if db, err := store.Open(ctx); !errors.Is(err, context.Canceled) || db != nil {
		t.Fatalf("cancelled startup returned %v, %v", db, err)
	}
}

const (
	session       = "51a935b3-1f24-4832-92e4-712ce2504917"
	otherSession  = "c57f0636-9391-43dd-9bcb-00dae2bfba4a"
	start         = 1767225600000000
	insertSession = `INSERT INTO sessions(session_id, project_id, issue_kind, issue_value, branch, working_tree, started_at, finished_at)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
)

func reject(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), query, args...)
	var failure interface{ Code() int }
	if !errors.As(err, &failure) || failure.Code()&255 != 19 {
		t.Fatalf("expected SQLite constraint failure for %s, got %v", query, err)
	}
}

func TestSessions(t *testing.T) {
	isolate(t, t.TempDir())
	db := openStore(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer server.Close()
	tree := filepath.Join(t.TempDir(), "missing")
	exec(t, db, "INSERT INTO projects VALUES ('ader'), (' ader ')")
	exec(t, db, insertSession, session, "ader", "prompt", "Preserve link selection across resize", "issue/link-navigation", "/src/ader-links", start, nil)
	exec(t, db, insertSession, otherSession, "ader", "url", server.URL, " feature ", tree, start, start)
	exec(t, db, insertSession, "a34aaf27-6877-4e16-ad37-ba859949e135", " ader ", "file", "issue text\n", "main", tree, start, start+1)
	for _, row := range [][]any{
		{nil, "prompt", start, nil},
		{"unknown", "prompt", start, nil},
		{"ader", "invalid", start, nil},
		{"ader", "prompt", nil, start},
		{"ader", "prompt", start, start - 1},
	} {
		reject(t, db, insertSession, "14918a50-d445-454a-aad7-fcc7922e77e1", row[0], row[1], "issue", "main", tree, row[2], row[3])
	}
	reject(t, db, insertSession, session, "ader", "prompt", "issue", "main", tree, start, nil)
	closeStore(t, db)
	db = openStore(t)
	scalar(t, db, 2, "SELECT count(*) FROM sessions WHERE project_id = 'ader'")
	scalar(t, db, 1, "SELECT count(*) FROM sessions WHERE project_id = ' ader ' AND issue_kind = 'file' AND issue_value = ?", "issue text\n")
	scalar(t, db, 1, "SELECT count(*) FROM sessions WHERE session_id = ? AND issue_kind = 'prompt' AND issue_value = ? AND branch = ? AND working_tree = ? AND started_at = ? AND finished_at IS NULL", session, "Preserve link selection across resize", "issue/link-navigation", "/src/ader-links", start)
	scalar(t, db, 1, "SELECT count(*) FROM sessions WHERE session_id = ? AND issue_kind = 'url' AND issue_value = ? AND branch = ? AND working_tree = ? AND started_at = ? AND finished_at = ?", otherSession, server.URL, " feature ", tree, start, start)
	if _, err := os.Stat(tree); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree changed: %v", err)
	}
	if requests.Load() != 0 {
		t.Error("the store fetched the issue URL")
	}
}

const insertStep = `INSERT INTO steps(session_id, task_id, name, started_at, finished_at, outcome, finish_observed)
 VALUES (?, ?, ?, ?, ?, ?, ?)`

func addSession(t *testing.T, db *sql.DB, id string) {
	t.Helper()
	exec(t, db, "INSERT INTO projects VALUES ('ader') ON CONFLICT DO NOTHING")
	exec(t, db, insertSession, id, "ader", "prompt", "issue", "main", "/missing", start, nil)
}

func TestSteps(t *testing.T) {
	isolate(t, t.TempDir())
	db := openStore(t)
	addSession(t, db, session)
	exec(t, db, insertStep, session, nil, "planning", start, nil, nil, false)
	exec(t, db, insertStep, session, 3, "implementation", start, start+1, "failed", false)
	exec(t, db, insertStep, session, 3, "implementation", start+1, start+1, "succeeded", false)
	exec(t, db, insertStep, session, 3, "handoff", start, start+2, "cancelled", false)
	exec(t, db, insertStep, session, nil, "review", start, start+3, "interrupted", true)
	reject(t, db, insertStep, otherSession, nil, "orphan", start, nil, nil, false)
	for _, row := range [][]any{
		{nil, nil, nil, false},
		{start, nil, "failed", false},
		{start, start, nil, false},
		{start, start - 1, "failed", false},
		{start, start, "unknown", false},
		{start, nil, nil, true},
		{start, start, "succeeded", true},
	} {
		reject(t, db, insertStep, session, 3, "invalid", row[0], row[1], row[2], row[3])
	}
	closeStore(t, db)
	db = openStore(t)
	scalar(t, db, 5, "SELECT count(*) FROM steps WHERE session_id = ?", session)
	scalar(t, db, 1, "SELECT count(*) FROM steps WHERE name = 'planning' AND task_id IS NULL AND started_at = ? AND finished_at IS NULL AND outcome IS NULL", start)
	scalar(t, db, 2, "SELECT count(DISTINCT step_id) FROM steps WHERE name = 'implementation' AND task_id = 3")
	scalar(t, db, "failed,succeeded", "SELECT group_concat(outcome) FROM (SELECT outcome FROM steps WHERE name = 'implementation' ORDER BY step_id)")
	scalar(t, db, 1, "SELECT count(*) FROM steps WHERE outcome = 'interrupted' AND finish_observed = 1 AND finished_at = ?", start+3)
}

const (
	insertInvocation = `INSERT INTO command_invocations
 (session_id, command, actor_id, task_id, step_id, started_at, finished_at, duration_ms, origin, outcome, error_code, response_bytes, retrospective, after_finish)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	insertEvent = `INSERT INTO events(session_id, invocation_id, actor_id, task_id, step_id, recorded_at, kind)
 VALUES (?, ?, ?, ?, ?, ?, ?)`
)

func TestHistory(t *testing.T) {
	isolate(t, t.TempDir())
	db := openStore(t)
	addSession(t, db, session)
	addSession(t, db, otherSession)
	exec(t, db, insertStep, session, 3, "implementation", start, nil, nil, false)
	exec(t, db, insertInvocation, session, "task-start", "agent", 3, nil, start, start, 0, "server", "failed", "busy", 40, false, false)
	exec(t, db, insertInvocation, otherSession, "task-show", nil, 3, nil, start, start, 0, "server", "succeeded", nil, 20, false, false)
	exec(t, db, insertInvocation, session, "task-start", "agent", 3, 1, start, start, 1, "server", "succeeded", nil, 30, false, false)
	exec(t, db, insertInvocation, session, "session-history", nil, nil, nil, start, start, 2, "server", "succeeded", nil, 50, true, true)
	exec(t, db, insertInvocation, session, "task-show", nil, 3, nil, start, start, nil, "client", "rejected", "invalid_input", nil, false, false)
	exec(t, db, insertInvocation, session, "session-status", nil, nil, nil, start, start+1, nil, "server", "interrupted", nil, nil, false, false)
	exec(t, db, insertInvocation, session, "session-status", nil, nil, nil, start, nil, nil, "server", "running", nil, nil, false, false)

	exec(t, db, insertEvent, session, 3, "agent", 3, nil, start, "task-started")
	exec(t, db, insertEvent, session, 3, "agent", 3, 1, start, "step-started")
	closeStore(t, db)
	db = openStore(t)
	scalar(t, db, "invocation_id,session_id,command,actor_id,task_id,step_id,started_at,finished_at,duration_ms,origin,outcome,error_code,response_bytes,retrospective,after_finish", "SELECT group_concat(name) FROM pragma_table_info('command_invocations')")
	scalar(t, db, "1,3,4,5,6,7", "SELECT group_concat(invocation_id) FROM (SELECT invocation_id FROM command_invocations WHERE session_id = ? ORDER BY invocation_id)", session)
	scalar(t, db, "1,3,5", "SELECT group_concat(invocation_id) FROM (SELECT invocation_id FROM command_invocations WHERE session_id = ? AND task_id = 3 ORDER BY invocation_id)", session)
	scalar(t, db, 2, "SELECT invocation_id FROM command_invocations WHERE session_id = ? AND task_id = 3", otherSession)
	scalar(t, db, 1, "SELECT count(*) FROM command_invocations WHERE invocation_id = 3 AND command = 'task-start' AND actor_id = 'agent' AND step_id = 1 AND duration_ms = 1 AND response_bytes = 30 AND outcome = 'succeeded'")
	scalar(t, db, 1, "SELECT count(*) FROM command_invocations WHERE invocation_id = 4 AND retrospective = 1 AND after_finish = 1")
	scalar(t, db, 1, "SELECT count(*) FROM command_invocations WHERE origin = 'client' AND outcome = 'rejected' AND error_code = 'invalid_input' AND response_bytes IS NULL AND duration_ms IS NULL")
	scalar(t, db, 2, "SELECT count(*) FROM command_invocations WHERE outcome = 'interrupted' AND duration_ms IS NULL")
	scalar(t, db, 0, "SELECT count(*) FROM command_invocations WHERE outcome = 'running' AND finished_at IS NULL")
	scalar(t, db, "task-started,step-started", "SELECT group_concat(kind) FROM (SELECT kind FROM events WHERE session_id = ? AND invocation_id = 3 ORDER BY event_id)", session)
	scalar(t, db, 0, "SELECT count(*) FROM events WHERE invocation_id = 4")
	for _, keys := range []string{"session_id,invocation_id", "session_id,task_id,invocation_id"} {
		scalar(t, db, 1, `SELECT count(*) FROM pragma_index_list('command_invocations') AS idx
   WHERE (SELECT group_concat(name) FROM pragma_index_info(idx.name)) = ?`, keys)
	}
}

func TestHistoryConstraints(t *testing.T) {
	isolate(t, t.TempDir())
	db := openStore(t)
	addSession(t, db, session)
	addSession(t, db, otherSession)
	exec(t, db, insertStep, session, 3, "implementation", start, nil, nil, false)
	exec(t, db, insertInvocation, session, "step-start", "agent", 3, 1, start, start, 0, "server", "succeeded", nil, 30, false, false)
	exec(t, db, insertInvocation, otherSession, "task-start", "agent", 3, nil, start, start, 0, "server", "succeeded", nil, 30, false, false)
	exec(t, db, insertEvent, session, 1, "agent", 3, 1, start, "step-started")
	for _, row := range [][]any{
		{"unknown", nil, start, start, "server", "succeeded"},
		{otherSession, 1, start, start, "server", "succeeded"},
		{session, nil, start, start - 1, "server", "succeeded"},
		{session, nil, start, start, "other", "succeeded"},
		{session, nil, start, start, "server", "unknown"},
		{session, nil, start, nil, "server", "succeeded"},
	} {
		reject(t, db, insertInvocation, row[0], "task-start", nil, 3, row[1], row[2], row[3], nil, row[4], row[5], nil, nil, false, false)
	}
	reject(t, db, insertEvent, "unknown", 1, "agent", nil, nil, start, "orphan")
	reject(t, db, insertEvent, otherSession, 1, "agent", 3, nil, start, "wrong invocation")
	reject(t, db, insertEvent, otherSession, 2, "agent", 3, 1, start, "wrong step")
	reject(t, db, insertEvent, session, nil, "agent", 3, 1, start, "missing invocation")
	reject(t, db, "UPDATE events SET kind = 'changed'")
	reject(t, db, "DELETE FROM events")
	reject(t, db, "INSERT OR REPLACE INTO events(event_id, session_id, invocation_id, actor_id, recorded_at, kind) VALUES (1, ?, 1, 'agent', ?, 'replaced')", session, start)
}

func independentDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeStore(t, db) })
	return db
}

func oldStore(t *testing.T, path string, version int64) *sql.DB {
	t.Helper()
	db := independentDB(t, path)
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if version == 0 {
		if _, err := provider.GetDBVersion(t.Context()); err != nil {
			t.Fatal(err)
		}
		return db
	}
	if _, err := provider.UpTo(t.Context(), version); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestAtomicUpgrade(t *testing.T) {
	path := isolate(t, t.TempDir())
	db := oldStore(t, path, 2)
	addSession(t, db, session)
	// The trigger fires only after both version 3 and the version 4 DDL ran.
	exec(t, db, `CREATE TRIGGER fail_upgrade BEFORE INSERT ON goose_db_version
 WHEN NEW.version_id = 4 AND EXISTS (SELECT 1 FROM goose_db_version WHERE version_id = 3)
 AND EXISTS (SELECT 1 FROM sqlite_schema WHERE name = 'events')
 BEGIN SELECT RAISE(ABORT, 'late migration failure'); END`)
	closeStore(t, db)
	failed, err := store.Open(t.Context())
	if failed != nil || err == nil || !strings.Contains(err.Error(), "late migration failure") {
		t.Fatalf("expected a failed upgrade and nil pool, got %v, %v", failed, err)
	}

	db = independentDB(t, path)
	scalar(t, db, "0,1,2", "SELECT group_concat(version_id) FROM (SELECT version_id FROM goose_db_version ORDER BY id)")
	scalar(t, db, "fail_upgrade,goose_db_version,projects,sessions", "SELECT group_concat(name) FROM (SELECT name FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*' ORDER BY name)")
	scalar(t, db, "ader", "SELECT project_id FROM projects")
	scalar(t, db, session, "SELECT session_id FROM sessions")
	exec(t, db, "DROP TRIGGER fail_upgrade")
	closeStore(t, db)

	db = openStore(t)
	exec(t, db, insertStep, session, nil, "review", start, nil, nil, false)
	closeStore(t, db)
	db = openStore(t)
	scalar(t, db, "0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,21,22", "SELECT group_concat(version_id) FROM (SELECT version_id FROM goose_db_version ORDER BY id)")
	scalar(t, db, session, "SELECT session_id FROM steps WHERE finished_at IS NULL")
	scalar(t, db, 0, "SELECT count(*) FROM events")
}

func TestInitializedStore(t *testing.T) {
	path := isolate(t, t.TempDir())
	db := oldStore(t, path, 0)
	scalar(t, db, 0, "SELECT version_id FROM goose_db_version")
	closeStore(t, db)
	db = openStore(t)
	scalar(t, db, "0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,21,22", "SELECT group_concat(version_id) FROM (SELECT version_id FROM goose_db_version ORDER BY id)")
}

func TestIncompatibleStore(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version int64
		change  string
	}{
		{"newer", 4, "INSERT INTO goose_db_version(version_id, is_applied) VALUES (99, 1)"},
		{"gap", 4, "DELETE FROM goose_db_version WHERE version_id = 2"},
		{"missing table", 4, "DROP TABLE events"},
		{"missing issue value", 2, "ALTER TABLE sessions DROP COLUMN issue_value"},
		{"renamed step name", 3, "ALTER TABLE steps RENAME COLUMN name TO label"},
		{"missing session index", 4, "DROP INDEX invocations_by_session"},
		{"missing task index", 4, "DROP INDEX invocations_by_task"},
		{"missing delete trigger", 4, "DROP TRIGGER events_no_delete"},
		{"wrong index order", 4, `DROP INDEX invocations_by_task;
			CREATE INDEX invocations_by_task ON command_invocations(task_id, session_id, invocation_id)`},
		{"ineffective trigger", 4, `DROP TRIGGER events_no_delete;
			CREATE TRIGGER events_no_delete BEFORE DELETE ON events BEGIN SELECT 1; END`},
		{"foreign database", -1, "CREATE TABLE sqliteXdata(value TEXT)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := isolate(t, t.TempDir())
			var db *sql.DB
			if tc.version == -1 {
				db = independentDB(t, path)
			} else {
				db = oldStore(t, path, tc.version)
				addSession(t, db, session)
			}
			exec(t, db, tc.change)
			closeStore(t, db)
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			failed, err := store.Open(t.Context())
			if failed != nil {
				closeStore(t, failed)
				t.Error("incompatible store returned a pool")
			}
			if err == nil {
				t.Error("expected incompatible store error")
			}
			after, err := os.ReadFile(path)
			if err != nil || string(before) != string(after) {
				t.Fatalf("incompatible database changed: %v", err)
			}
		})
	}
}

func TestActivityUpgrade(t *testing.T) {
	path := isolate(t, t.TempDir())
	db := oldStore(t, path, 4)
	addSession(t, db, session)
	addSession(t, db, otherSession)
	addSession(t, db, "step")
	addSession(t, db, "open")
	addSession(t, db, "new")
	exec(t, db, "UPDATE sessions SET finished_at=? WHERE session_id=?", start+1, otherSession)
	exec(t, db, insertStep, session, 3, "old", start, start+2, "failed", false)
	exec(t, db, insertStep, "step", 3, "retry", start, start+4, "succeeded", false)
	exec(t, db, insertStep, "open", nil, "review", start+5, nil, nil, false)
	exec(t, db, insertInvocation, session, "step-start", nil, 3, 1, start, start+99, 0, "server", "succeeded", nil, 30, false, false)
	exec(t, db, insertEvent, session, 1, nil, 3, 1, start+3, "step-started")
	exec(t, db, `CREATE TRIGGER fail_activity BEFORE INSERT ON goose_db_version
 WHEN NEW.version_id=5 BEGIN SELECT RAISE(ABORT,'activity failure'); END`)
	closeStore(t, db)
	if failed, err := store.Open(t.Context()); failed != nil || err == nil || !strings.Contains(err.Error(), "activity failure") {
		t.Fatalf("upgrade %v: %v", failed, err)
	}
	db = independentDB(t, path)
	scalar(t, db, 4, "SELECT max(version_id) FROM goose_db_version")
	scalar(t, db, 0, "SELECT count(*) FROM pragma_table_info('sessions') WHERE name='last_activity_at'")
	exec(t, db, "DROP TRIGGER fail_activity")
	closeStore(t, db)
	for range 2 {
		db = openStore(t)
		for id, want := range map[string]int64{session: start + 3, otherSession: start + 1, "step": start + 4, "open": start + 5, "new": start} {
			scalar(t, db, want, "SELECT last_activity_at FROM sessions WHERE session_id=?", id)
		}
		scalar(t, db, 1, "SELECT count(*) FROM steps JOIN events USING(session_id,task_id,step_id) WHERE name='old' AND task_id=3 AND outcome='failed'")
		closeStore(t, db)
	}
}

func TestTasksUpgrade(t *testing.T) {
	path := isolate(t, t.TempDir())
	db := oldStore(t, path, 5)
	addSession(t, db, session)
	exec(t, db, insertStep, session, 3, "legacy", start, start+1, "failed", false)
	exec(t, db, insertInvocation, session, "step-start", nil, 3, 1, start, start, 0, "server", "succeeded", nil, 30, false, false)
	exec(t, db, insertEvent, session, 1, nil, 3, 1, start, "step-started")
	closeStore(t, db)
	db = openStore(t)
	scalar(t, db, 0, "SELECT count(*) FROM tasks")
	exec(t, db, "INSERT INTO tasks VALUES (?,3,'open')", session)
	reject(t, db, "INSERT INTO tasks VALUES (?,3,'closed')", session)
	reject(t, db, "INSERT INTO tasks VALUES (?,0,'open')", session)
	reject(t, db, "INSERT INTO tasks VALUES (?,1,'other')", session)
	reject(t, db, "INSERT INTO tasks VALUES (?,1,'open')", otherSession)
	closeStore(t, db)
	db = openStore(t)
	scalar(t, db, 1, "SELECT count(*) FROM tasks WHERE task_id=3 AND state='open'")
	scalar(t, db, 1, "SELECT count(*) FROM steps JOIN events USING(session_id,step_id,task_id) WHERE name='legacy' AND outcome='failed'")
}

func TestPlanUpgrade(t *testing.T) {
	path := isolate(t, t.TempDir())
	db := oldStore(t, path, 6)
	addSession(t, db, session)
	exec(t, db, "INSERT INTO tasks VALUES (?,3,'closed')", session)
	exec(t, db, insertStep, session, 3, "legacy", start, start+1, "failed", false)
	exec(t, db, insertStep, session, 4, "other", start, start+1, "failed", false)
	closeStore(t, db)
	for range 2 {
		db = openStore(t)
		scalar(t, db, 22, "SELECT max(version_id) FROM goose_db_version")
		scalar(t, db, 1, "SELECT count(*) FROM tasks WHERE state='closed' AND task_id=3")
		scalar(t, db, 2, "SELECT count(*) FROM steps WHERE task_id IN (3,4)")
		scalar(t, db, 1, "SELECT count(*) FROM tasks")
		closeStore(t, db)
	}
}

func TestDecisionUpgrade(t *testing.T) {
	path := isolate(t, t.TempDir())
	db := oldStore(t, path, 7)
	addSession(t, db, session)
	exec(t, db, "INSERT INTO plans VALUES (?,1,?)", session, `{"Goal":"Goal","Tasks":[{"ID":3,"Summary":"Three"}]}`)
	exec(t, db, insertInvocation, session, "plan-import", nil, nil, nil, start, start, 0, "server", "succeeded", nil, 30, false, false)
	exec(t, db, "INSERT INTO events(session_id,invocation_id,recorded_at,kind,revision) VALUES (?,1,?,'plan-imported',1)", session, start)
	exec(t, db, "INSERT INTO tasks VALUES (?,3,'closed')", session)
	exec(t, db, insertStep, session, 3, "legacy", start, start+1, "failed", false)
	exec(t, db, insertStep, session, 4, "other", start, start+1, "failed", false)
	closeStore(t, db)
	for range 2 {
		db = openStore(t)
		scalar(t, db, 22, "SELECT max(version_id) FROM goose_db_version")
		scalar(t, db, 1, "SELECT count(*) FROM tasks WHERE state='closed' AND task_id=3")
		scalar(t, db, 1, "SELECT count(*) FROM plans JOIN events USING(session_id,revision) WHERE kind='plan-imported' AND json_extract(definition,'$.Goal')='Goal'")
		scalar(t, db, 2, "SELECT count(*) FROM steps WHERE task_id IN (3,4)")
		scalar(t, db, 1, "SELECT count(*) FROM tasks")
		closeStore(t, db)
	}
}

func TestWorkflowUpgrade(t *testing.T) {
	path := isolate(t, t.TempDir())
	db := oldStore(t, path, 8)
	addSession(t, db, session)
	addSession(t, db, otherSession)
	exec(t, db, "INSERT INTO tasks VALUES (?,3,'open'),(?,4,'open'),(?,3,'open')", session, session, otherSession)
	exec(t, db, "INSERT INTO plans VALUES (?,1,?)", session, `{"Goal":"Links","Tasks":[{"ID":3,"Summary":"Three"},{"ID":4,"Summary":"Four"}]}`)
	exec(t, db, insertInvocation, session, "plan-approve", "owner", nil, nil, start, start, 0, "server", "succeeded", nil, 30, false, false)
	exec(t, db, "INSERT INTO events(session_id,invocation_id,recorded_at,kind,revision) VALUES (?,1,?,'plan-approved',1)", session, start)
	exec(t, db, insertStep, session, 3, "implementation", start, nil, nil, false)
	exec(t, db, insertInvocation, session, "task-start", "Ada", 3, 1, start, start, 0, "server", "succeeded", nil, 30, false, false)
	exec(t, db, "INSERT INTO events(session_id,invocation_id,actor_id,task_id,recorded_at,kind,revision) VALUES (?,2,'Ada',3,?,'task-started',1)", session, start)
	exec(t, db, "INSERT INTO events(session_id,invocation_id,actor_id,task_id,step_id,recorded_at,kind,revision) VALUES (?,2,'Ada',3,1,?,'step-started',1)", session, start)
	closeStore(t, db)
	for range 2 {
		db = openStore(t)
		next, err := store.SessionNext(db)(t.Context(), session)
		if err != nil || next.Action != "continue" || next.Actor != "Ada" || next.TaskID == nil || *next.TaskID != 3 {
			t.Fatal(next, err)
		}
		reject(t, db, "INSERT INTO task_dependencies VALUES (?,1,3,4)", otherSession)
		reject(t, db, "INSERT INTO task_dependencies VALUES (?,1,3,3)", session)
		reject(t, db, "INSERT INTO task_blocks VALUES (?,4,'Hold')", otherSession)
		exec(t, db, "INSERT OR IGNORE INTO task_blocks VALUES (?,3,'Other')", otherSession)
		closeStore(t, db)
	}
}
func TestHandoffUpgrade(t *testing.T) {
	path := isolate(t, t.TempDir())
	db := oldStore(t, path, 10)
	addSession(t, db, session)
	exec(t, db, "INSERT INTO tasks VALUES (?,3,'open')", session)
	exec(t, db, `INSERT INTO task_handoffs VALUES (1,?,3,'Ada','["old"]','[]','[]','[]')`, session)
	closeStore(t, db)
	db = openStore(t)
	scalar(t, db, 22, "SELECT max(version_id) FROM goose_db_version")
	scalar(t, db, 1, `SELECT count(*) FROM task_handoffs WHERE reporter='Ada' AND done='["old"]'`)
	scalar(t, db, 0, "SELECT count(*) FROM events")
}
func TestCheckUpgrade(t *testing.T) {
	path := isolate(t, t.TempDir())
	db := oldStore(t, path, 11)
	addSession(t, db, session)
	exec(t, db, "INSERT INTO tasks VALUES (?,3,'open')", session)
	exec(t, db, insertStep, session, 3, "legacy", start, start+1, "failed", false)
	exec(t, db, insertInvocation, session, "step-finish", nil, 3, 1, start, start, 0, "server", "succeeded", nil, 30, false, false)
	exec(t, db, insertEvent, session, 1, nil, 3, 1, start, "step-finished")
	closeStore(t, db)
	for range 2 {
		db = openStore(t)
		scalar(t, db, 22, "SELECT max(version_id) FROM goose_db_version")
		scalar(t, db, 1, "SELECT count(*) FROM steps JOIN events USING(session_id,step_id,task_id) WHERE name='legacy' AND outcome='failed' AND kind='step-finished'")
		closeStore(t, db)
	}
}

func TestPlanTranslationUpgrade(t *testing.T) {
	path := isolate(t, t.TempDir())
	db := oldStore(t, path, 17)
	addSession(t, db, session)
	exec(t, db, "INSERT INTO plans VALUES (?,1,?)", session, `{"Goal":"Read","Tasks":[{"ID":1,"Summary":"Read"}]}`)
	exec(t, db, insertInvocation, session, "plan-import", nil, nil, nil, start, start, 0, "server", "succeeded", nil, 30, false, false)
	exec(t, db, "INSERT INTO events(session_id,invocation_id,recorded_at,kind,revision) VALUES (?,1,?,'plan-imported',1)", session, start)
	exec(t, db, `CREATE TRIGGER fail_translation_upgrade BEFORE INSERT ON goose_db_version
 WHEN NEW.version_id = 19 AND EXISTS (SELECT 1 FROM sqlite_schema WHERE name='plan_translations')
 BEGIN SELECT RAISE(ABORT,'translation migration failure'); END`)
	closeStore(t, db)
	if failed, err := store.Open(t.Context()); failed != nil || err == nil || !strings.Contains(err.Error(), "translation migration failure") {
		t.Fatalf("expected migration failure, got %v", err)
	}
	db = independentDB(t, path)
	scalar(t, db, 17, "SELECT max(version_id) FROM goose_db_version")
	scalar(t, db, 0, "SELECT count(*) FROM sqlite_schema WHERE name='plan_translations'")
	scalar(t, db, 0, "SELECT count(*) FROM sqlite_schema WHERE name='delete_session_records'")
	exec(t, db, "DROP TRIGGER fail_translation_upgrade")
	closeStore(t, db)
	for range 2 {
		db = openStore(t)
		scalar(t, db, 22, "SELECT max(version_id) FROM goose_db_version")
		scalar(t, db, 0, "SELECT count(*) FROM plan_translations")
		scalar(t, db, 1, `SELECT count(*) FROM plans JOIN events USING(session_id,revision) WHERE kind='plan-imported' AND json_extract(definition,'$.Goal')='Read'`)
		closeStore(t, db)
	}
}

func TestCheckBatchUpgrade(t *testing.T) {
	path := isolate(t, t.TempDir())
	db := oldStore(t, path, 19)
	addSession(t, db, session)
	closeStore(t, db)
	db = openStore(t)
	defer closeStore(t, db)
	scalar(t, db, 22, "SELECT max(version_id) FROM goose_db_version")
	scalar(t, db, 1, "SELECT count(*) FROM sessions WHERE session_id=?", session)
	exec(t, db, "INSERT INTO check_batches VALUES (?,zeroblob(32),zeroblob(32),'{}')", session)
	exec(t, db, "DELETE FROM sessions WHERE session_id=?", session)
	scalar(t, db, 0, "SELECT count(*) FROM check_batches")
}
