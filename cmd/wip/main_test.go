package main_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/volkovku/wip/internal/server/store"
	"golang.org/x/sys/unix"
	_ "modernc.org/sqlite"
)

var sharedCLI = sync.OnceValues(func() (string, error) {
	return buildTestCLI(buildDir, "testBuildID")
})

var buildDir string

func TestMain(m *testing.M) {
	var err error
	buildDir, err = os.MkdirTemp("/var/tmp", "wip-test-cli.*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	status := m.Run()
	if err := os.RemoveAll(buildDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		status = 1
	}
	os.Exit(status)
}

func buildTestCLI(dir, variable string) (string, error) {
	marker := rand.Text()
	binary := filepath.Join(dir, "wip")
	build := exec.Command("go", "build", "-tags=wiptest", "-trimpath", "-ldflags", "-X github.com/volkovku/wip/internal/server/bootstrap."+variable+"="+marker, "-o", binary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		return "", fmt.Errorf("build wip: %w: %s", err, out)
	}
	image, err := os.ReadFile(binary)
	if err != nil || !bytes.Contains(image, []byte(marker)) {
		return "", errors.New("missing test ownership hook")
	}
	return binary, nil
}

func TestIsolationGuard(t *testing.T) {
	if _, err := buildTestCLI(t.TempDir(), "misspelledName"); err == nil || err.Error() != "missing test ownership hook" {
		t.Fatalf("expected a missing test ownership hook: %v", err)
	}
}
func TestServerReadiness(t *testing.T) {
	t.Parallel()
	home, binary, scope := isolated(t)
	runtime := filepath.Join(home, "runtime")
	data := filepath.Join(home, "data")
	run := func(name, dataHome string) string {
		return output(t, command(t, binary, home, dataHome, name, "--json"))
	}

	if got := run("server-state", data); got != "{\"state\":\"stopped\",\"endpoint\":null}\n" {
		t.Fatalf("before launch: %q", got)
	}
	started := run("server-start", data)
	owner := testOwner(t, scope).Pid
	var result struct{ Endpoint string }
	if err := json.Unmarshal([]byte(started), &result); err != nil || !strings.HasPrefix(result.Endpoint, "http://127.0.0.1:") || !strings.HasSuffix(result.Endpoint, "/rpc") {
		t.Fatalf("start: %q", started)
	}
	if want := `{"state":"running","endpoint":"` + result.Endpoint + "\"}\n"; started != want {
		t.Fatalf("start: %q", started)
	}
	for fd := range 3 {
		target, err := os.Readlink(filepath.Join("/proc", strconv.Itoa(owner), "fd", strconv.Itoa(fd)))
		if err != nil || target != "/dev/null" {
			t.Fatalf("server fd %d: %q, %v", fd, target, err)
		}
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(data, "wip", "wip.db")+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var versions string
	if err := db.QueryRow("SELECT group_concat(version_id) FROM (SELECT version_id FROM goose_db_version ORDER BY id)").Scan(&versions); err != nil || versions != "0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,21,22" {
		t.Fatalf("migrations: %q, %v", versions, err)
	}
	record, err := os.ReadFile(filepath.Join(runtime, "wip", "server.json"))
	if err != nil {
		t.Fatal(err)
	}
	var discovery struct{ Endpoint, Credential string }
	if err := json.Unmarshal(record, &discovery); err != nil || discovery.Endpoint != result.Endpoint || discovery.Credential == "" {
		t.Fatal("invalid discovery record")
	}
	if strings.Contains(started, discovery.Credential) {
		t.Fatal("credential in CLI output")
	}
	const request = `{"jsonrpc":"2.0","id":7,"method":"server.state","params":{}}`
	mac := hmac.New(sha256.New, []byte(discovery.Credential))
	mac.Write([]byte(request))
	client := &http.Client{Timeout: 2 * time.Second}
	for _, auth := range []string{"", "Wip " + hex.EncodeToString(mac.Sum(nil))} {
		req, err := http.NewRequest("POST", result.Endpoint, strings.NewReader(request))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", auth)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if auth == "" {
			if resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("unauthenticated status: %d", resp.StatusCode)
			}
			continue
		}
		if want := `{"jsonrpc":"2.0","id":7,"result":` + strings.TrimSpace(started) + "}\n"; resp.StatusCode != http.StatusOK || string(body) != want {
			t.Fatalf("state exchange: %d %q", resp.StatusCode, body)
		}
	}
	if got := run("server-state", data); got != started {
		t.Fatalf("state: %q", got)
	}
	other := filepath.Join(home, "other")
	if got := run("server-start", other); got != started {
		t.Fatalf("repeat start: %q", got)
	}
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Fatalf("second data directory: %v", err)
	}
}

func TestServerCleanupAfterRestart(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"normal", "missing discovery record"} {
		t.Run(name, func(t *testing.T) {
			var scope string
			t.Run("restart", func(t *testing.T) {
				cmd, _, socket := sessionServerWithScope(t)
				scope = socket
				output(t, cmd("server-stop"))
				output(t, cmd("server-start"))
				if name == "missing discovery record" {
					path := filepath.Join(cmd("server-state").Dir, "runtime", "wip", "server.json")
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				}
			})
			if scope == "" {
				return
			}
			pid, _, err := testPeer(scope)
			if errors.Is(err, unix.ECONNREFUSED) {
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			killTestOwner(t, testOwner(t, scope), scope)
			t.Fatalf("restarted server %d survived test cleanup", pid)
		})
	}
}

func testOwner(t *testing.T, scope string) *os.Process {
	t.Helper()
	pid, _, err := testPeer(scope)
	if err != nil {
		t.Fatal(err)
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { proc.Release() })
	return proc
}

// A test can restart the server several times. Resolve the current owner of
// its private socket before cleanup removes the binary and runtime record.
func stopTestServer(t *testing.T, binary, scope string) {
	t.Helper()
	pid, id, err := testPeer(scope)
	if errors.Is(err, unix.ECONNREFUSED) {
		return
	}
	if err != nil {
		t.Error(err)
		return
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		t.Error(err)
		return
	}
	defer proc.Release()

	// t.Context is already cancelled during cleanup.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "server-stop")
	cmd.Env = []string{"WIP_TEST_SCOPE=" + scope, "TMPDIR=/var/tmp", "GOTMPDIR=/var/tmp", "XDG_RUNTIME_DIR=" + filepath.Dir(binary) + "/runtime"}
	if err := cmd.Run(); err == nil {
		return
	}

	// A test may have damaged discovery. Only kill the same verified owner.
	currentPID, currentID, err := testPeer(scope)
	if errors.Is(err, unix.ECONNREFUSED) {
		return
	}
	if err != nil || currentPID != pid || currentID != id {
		t.Errorf("cannot verify test server %d during cleanup: %v", pid, err)
		return
	}
	killTestOwner(t, proc, scope)
}

func killTestOwner(t *testing.T, proc *os.Process, scope string) {
	t.Helper()
	if err := proc.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		conn, err := net.DialTimeout("unix", scope, time.Second)
		if errors.Is(err, unix.ECONNREFUSED) {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		conn.Close()
		if time.Now().After(deadline) {
			t.Fatal("ownership socket remained bound after forced exit")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func testPeer(scope string) (int, string, error) {
	conn, err := net.DialTimeout("unix", scope, time.Second)
	if err != nil {
		return 0, "", err
	}
	defer conn.Close()
	raw, err := conn.(*net.UnixConn).SyscallConn()
	if err != nil {
		return 0, "", err
	}
	var peer *unix.Ucred
	var peerErr error
	if err := raw.Control(func(fd uintptr) {
		peer, peerErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return 0, "", err
	}
	if peerErr != nil {
		return 0, "", peerErr
	}
	conn.SetReadDeadline(time.Now().Add(time.Second))
	id, err := io.ReadAll(io.LimitReader(conn, 65))
	if err != nil || len(id) != 64 {
		return 0, "", errors.New("invalid owner fingerprint")
	}
	return int(peer.Pid), string(id), nil
}

func TestProvisionalServer(t *testing.T) {
	t.Parallel()
	home, binary, _ := isolated(t)
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	parent := os.NewFile(uintptr(pair[0]), "parent")
	defer parent.Close()
	child := os.NewFile(uintptr(pair[1]), "child")
	defer child.Close()
	cmd := command(t, binary, home, home+"/data", "__serve")
	cmd.ExtraFiles = []*os.File{child}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	child.Close()
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	parent.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := bufio.NewReader(parent).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	state := func() string {
		return output(t, command(t, binary, home, home+"/data", "server-state"))
	}
	if got := state(); got != "unavailable\n" {
		t.Fatalf("provisional state: %q", got)
	}
	if _, err := os.Stat(filepath.Join(home, "runtime", "wip", "server.json")); !os.IsNotExist(err) {
		t.Fatalf("provisional discovery record: %v", err)
	}
	parent.Close()
	if err := cmd.Wait(); err == nil {
		t.Fatal("abandoned startup succeeded")
	}
	if got := state(); got != "stopped\n" {
		t.Fatalf("after abort: %q", got)
	}
}

func isolated(t *testing.T) (string, string, string) {
	t.Helper()
	home, binary, scope := testFixture(t)
	t.Cleanup(func() { stopTestServer(t, binary, scope) })
	return home, binary, scope
}

// A synthetic owner manages its own listener. Only real server fixtures
// need stopTestServer to probe and verify a peer at cleanup.
func testFixture(t *testing.T) (string, string, string) {
	t.Helper()
	shared, err := sharedCLI()
	if err != nil {
		t.Fatal(err)
	}
	scope := "@wip.test." + rand.Text()
	home := filepath.Join(buildDir, scope)
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(home); err != nil {
			t.Error(err)
		}
	})
	binary := filepath.Join(home, "wip")
	if err := os.Link(shared, binary); err != nil {
		t.Fatal(err)
	}
	return home, binary, scope
}

func command(t *testing.T, binary, dir, data string, args ...string) *exec.Cmd {
	t.Helper()
	home := filepath.Dir(binary)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = dir
	cmd.Env = []string{"WIP_TEST_SCOPE=" + filepath.Base(home), "HOME=" + home, "XDG_DATA_HOME=" + data, "XDG_RUNTIME_DIR=" + home + "/runtime", "TMPDIR=/var/tmp", "GOTMPDIR=/var/tmp"}
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

func output(t *testing.T, cmd *exec.Cmd) string {
	t.Helper()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || stderr.Len() != 0 {
		t.Fatalf("%s: %v, stderr %q", cmd.Args[1], err, stderr.String())
	}
	return string(out)
}

func failure(t *testing.T, cmd *exec.Cmd, hint string) {
	t.Helper()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 || len(out) != 0 || !strings.Contains(stderr.String(), hint) {
		t.Fatalf("%s: %v, stdout %q, stderr %q", cmd.Args[1], err, out, stderr.String())
	}
}

func TestCompetingStarts(t *testing.T) {
	t.Parallel()
	home, binary, _ := isolated(t)
	dirs := []string{t.TempDir(), t.TempDir()}
	data := []string{home + "/data1", home + "/data2"}
	var children [2]*exec.Cmd
	var outputs [2]bytes.Buffer
	for i := range children {
		cmd := command(t, binary, dirs[i], data[i], "server-start")
		cmd.Stdout = &outputs[i]
		children[i] = cmd
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
	}
	for i, cmd := range children {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
	}
	url := outputs[0].String()
	if !strings.HasPrefix(url, "http://127.0.0.1:") || url != outputs[1].String() {
		t.Fatalf("endpoints: %q, %q", url, outputs[1].String())
	}
	count := 0
	for _, path := range data {
		if _, err := os.Stat(path + "/wip/wip.db"); err == nil {
			count++
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if count != 1 {
		t.Fatalf("opened %d stores", count)
	}
}

func TestStartupRecovery(t *testing.T) {
	t.Parallel()
	home, binary, _ := isolated(t)
	data := home + "/data"
	start := func() *exec.Cmd { return command(t, binary, home, data, "server-start", "--json") }
	state := func() string { return output(t, command(t, binary, home, data, "server-state")) }
	if err := os.WriteFile(data, nil, 0600); err != nil {
		t.Fatal(err)
	}
	failure(t, start(), "store")
	if got := state(); got != "stopped\n" {
		t.Fatalf("after bad data home: %q", got)
	}
	if err := os.Remove(data); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(data+"/wip", 0700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", data+"/wip/wip.db")
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("CREATE TABLE projects(incompatible TEXT)")
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	failure(t, start(), "store")
	if got := state(); got != "stopped\n" {
		t.Fatalf("after incompatible schema: %q", got)
	}
	if err := os.Remove(data + "/wip/wip.db"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(home+"/runtime", nil, 0600); err != nil {
		t.Fatal(err)
	}
	failure(t, start(), "runtime")
	if got := state(); got != "stopped\n" {
		t.Fatalf("after bad runtime: %q", got)
	}
	if err := os.Remove(home + "/runtime"); err != nil {
		t.Fatal(err)
	}
	first := output(t, start())
	if got := output(t, start()); got != first {
		t.Fatalf("retry: %q", got)
	}
}

func TestUnsafeDiscovery(t *testing.T) {
	t.Parallel()
	home, binary, scope := isolated(t)
	data := home + "/data"
	path := home + "/runtime/wip/server.json"
	state := func() string { return output(t, command(t, binary, home, data, "server-state")) }
	var calls atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
	}))
	defer other.Close()
	stale := []byte(`{"endpoint":"` + other.URL + `/rpc","credential":"stale"}`)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, stale, 0600); err != nil {
		t.Fatal(err)
	}
	if got := state(); got != "stopped\n" {
		t.Fatalf("stale record: %q", got)
	}
	if _, err := os.Stat(data); !os.IsNotExist(err) {
		t.Fatalf("unexpected store: %v", err)
	}
	owner, err := net.Listen("unix", scope)
	if err != nil {
		t.Fatal(err)
	}
	if got := state(); got != "unavailable\n" {
		owner.Close()
		t.Fatalf("owner without discovery: %q", got)
	}
	owner.Close()
	live := output(t, command(t, binary, home, data, "server-start"))
	record, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{stale, []byte(`{"endpoint":"http://192.0.2.1:1234/rpc","credential":"bad"}`), []byte("{"), bytes.Replace(record, []byte(`"credential":"`), []byte(`"credential":"wrong`), 1)} {
		if err := os.WriteFile(path, bad, 0600); err != nil {
			t.Fatal(err)
		}
		if got := state(); got != "unavailable\n" {
			t.Fatalf("invalid record: %q", got)
		}
	}
	if err := os.WriteFile(path, record, 0600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{path, filepath.Dir(path)} {
		if err := os.Chmod(target, 0755); err != nil {
			t.Fatal(err)
		}
		if got := state(); got != "unavailable\n" {
			t.Fatalf("unsafe permissions: %q", got)
		}
		if err := os.Chmod(target, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if got := state(); got != "running "+live || calls.Load() != 0 {
		t.Fatalf("recovered state: %q, external requests: %d", got, calls.Load())
	}
}

func TestShutdownRecovery(t *testing.T) {
	home, binary, scope := isolated(t)
	data := home + "/data"
	t.Cleanup(xdg.Reload)
	t.Setenv("XDG_DATA_HOME", data)
	xdg.Reload()
	run := func(args ...string) string {
		return output(t, command(t, binary, home, data, args...))
	}
	open := func() *sql.DB {
		t.Helper()
		db, err := store.Open(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	db := open()
	_, err := db.Exec(`INSERT INTO projects VALUES ('ader');
		INSERT INTO sessions(session_id, project_id, issue_kind, issue_value, branch, working_tree, started_at, finished_at)
		VALUES ('51a935b3-1f24-4832-92e4-712ce2504917','ader','prompt','issue','main','/missing',1767225600000000,NULL);
		INSERT INTO steps(session_id, task_id, name, started_at, finished_at, outcome, finish_observed)
		VALUES ('51a935b3-1f24-4832-92e4-712ce2504917',NULL,'planning',1767225600000000,NULL,NULL,0)`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	check := func() {
		t.Helper()
		db := open()
		defer db.Close()
		var count int
		err := db.QueryRow(`SELECT count(*) FROM sessions s JOIN steps p ON p.session_id=s.session_id
			WHERE s.session_id='51a935b3-1f24-4832-92e4-712ce2504917' AND s.project_id='ader' AND s.working_tree='/missing'
			AND s.started_at=1767225600000000 AND s.finished_at IS NULL AND p.name='planning'
			AND p.started_at=1767225600000000 AND p.finished_at IS NULL AND p.outcome IS NULL
			AND (SELECT count(*) FROM sessions)=1 AND (SELECT count(*) FROM steps)=1
			AND (SELECT count(*) FROM events)=0 AND (SELECT count(*) FROM command_invocations)=0`).Scan(&count)
		if err != nil || count != 1 {
			t.Fatalf("session recovery: %d, %v", count, err)
		}
	}
	failure(t, command(t, binary, home, data, "server-stop", "--json"), "wip server-start")
	path := home + "/runtime/wip/server.json"
	for _, stop := range []string{"server-stop", "kill", "servser-stop"} {
		url := run("server-start")
		owner := testOwner(t, scope)
		if got := run("server-state"); got != "running "+url {
			t.Fatalf("state: %q", got)
		}
		if stop == "kill" {
			killTestOwner(t, owner, scope)
			if _, err := os.Stat(path); err != nil {
				t.Fatal("expected stale record after forced exit")
			}
		} else {
			if got := run(stop, "--json"); got != "{\"state\":\"stopped\",\"endpoint\":null}\n" {
				t.Fatalf("%s: %q", stop, got)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("discovery after %s: %v", stop, err)
			}
		}
		if got := run("server-state"); got != "stopped\n" {
			t.Fatalf("after %s: %q", stop, got)
		}
		check()
	}
}

func TestDrainOnStop(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"normal", "successor"} {
		t.Run(name, func(t *testing.T) { drainOnStop(t, name == "successor") })
	}
}

func drainOnStop(t *testing.T, successor bool) {
	home, binary, scope := isolated(t)
	data := home + "/data"
	url := strings.TrimSpace(output(t, command(t, binary, home, data, "server-start")))
	record, err := os.ReadFile(home + "/runtime/wip/server.json")
	if err != nil {
		t.Fatal(err)
	}
	var current struct{ Credential string }
	if err := json.Unmarshal(record, &current); err != nil {
		t.Fatal(err)
	}
	host := strings.TrimSuffix(strings.TrimPrefix(url, "http://"), "/rpc")
	conn, err := net.DialTimeout("tcp", host, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	const body = `{"jsonrpc":"2.0","id":9,"method":"server.state","params":{}}`
	mac := hmac.New(sha256.New, []byte(current.Credential))
	mac.Write([]byte(body))
	fmt.Fprintf(conn, "POST /rpc HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\nAuthorization: Wip %x\r\nExpect: 100-continue\r\n\r\n", host, len(body), mac.Sum(nil))
	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, nil)
	if err != nil || resp.StatusCode != 100 {
		t.Fatalf("initial response: %v, %v", resp, err)
	}
	stop := command(t, binary, home, data, "server-stop")
	var out bytes.Buffer
	stop.Stdout = &out
	if err := stop.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if stop.ProcessState == nil {
			stop.Process.Kill()
			stop.Wait()
		}
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		check, err := net.DialTimeout("tcp", host, 100*time.Millisecond)
		if err != nil {
			break
		}
		check.Close()
		if time.Now().After(deadline) {
			t.Fatal("listener did not close")
		}
	}
	if _, err := os.Stat(home + "/runtime/wip/server.json"); err != nil {
		t.Fatalf("record removed before drain: %v", err)
	}
	if successor {
		// Hold the client after the stop acknowledgement until the next owner binds.
		if err := stop.Process.Signal(unix.SIGSTOP); err != nil {
			t.Fatal(err)
		}
		var info unix.Siginfo
		if err := unix.Waitid(unix.P_PID, stop.Process.Pid, &info, unix.WSTOPPED|unix.WNOWAIT, nil); err != nil {
			t.Fatal(err)
		}
	}
	replacement := []byte(`{"endpoint":"http://127.0.0.1:1234/rpc","credential":"next"}`)
	path := home + "/runtime/wip/server.json"
	if err := os.WriteFile(path, replacement, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(conn, body); err != nil {
		t.Fatal(err)
	}
	resp, err = http.ReadResponse(reader, nil)
	if err != nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("pending request: %v, %v", resp, err)
	}
	resp.Body.Close()
	if successor {
		for {
			listener, err := net.Listen("unix", scope)
			if err == nil {
				defer listener.Close()
				break
			}
			if !errors.Is(err, unix.EADDRINUSE) || time.Now().After(deadline) {
				t.Fatalf("replacement owner: %v", err)
			}
		}
		if err := stop.Process.Signal(unix.SIGCONT); err != nil {
			t.Fatal(err)
		}
	}
	if err := stop.Wait(); err != nil || out.String() != "stopped\n" {
		t.Fatalf("stop: %q, %v", out.String(), err)
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, replacement) {
		t.Fatal("shutdown removed another instance’s record")
	}
}

func TestOfflineCommands(t *testing.T) {
	t.Parallel()
	home, binary, _ := isolated(t)
	data := home + "/data"
	const session = "51a935b3-1f24-4832-92e4-712ce2504917"
	var calls atomic.Int32
	url := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer url.Close()
	for _, args := range [][]string{
		{"session-status", "--session-id", session, "--json"},
		{"session-next", "--session-id", session}, {"task-list", "--session-id", session}, {"task-show", "3", "--session-id", session},
		{"step-start", "review", "--session-id", session, "--json"},
		{"step-finish", "1", "--session-id", session, "--outcome", "failed"},
		{"session-start", "--project-id", "ader", "--issue", url.URL, "--branch", "main", "--working-tree", "/missing"},
		{"project-list", "--json"},
		{"session-list"},
	} {
		failure(t, command(t, binary, home, data, args...), "wip server-start")
	}
	bad := command(t, binary, home, data, "session-status", "--session-id", "bad", "--json")
	var stderr bytes.Buffer
	bad.Stderr = &stderr
	out, err := bad.Output()
	if err == nil || bad.ProcessState.ExitCode() != 2 || len(out) != 0 || !strings.Contains(stderr.String(), "--session-id must be a UUID") {
		t.Fatalf("validation: %v, %q, %q", err, out, stderr.String())
	}
	if got := output(t, command(t, binary, home, data, "server-state")); got != "stopped\n" || calls.Load() != 0 {
		t.Fatalf("offline state: %q, external requests: %d", got, calls.Load())
	}
	for _, path := range []string{data, home + "/runtime"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected files at %q: %v", path, err)
		}
	}
}

func TestDistinctOwnershipScopes(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, name := range []string{"first", "second"} {
		t.Run(name, func(t *testing.T) {
			_, _, scope := isolated(t)
			if seen[scope] {
				t.Fatalf("reused ownership scope %q", scope)
			}
			seen[scope] = true
		})
	}
}

func TestTestScopeValidation(t *testing.T) {
	t.Parallel()
	home, binary, scope := isolated(t)
	for _, value := range []string{"", "@wip.server", "@wip.test.", scope + "/", "@wip.test." + strings.Repeat("x", 26)} {
		cmd := command(t, binary, home, home+"/data", "server-state")
		cmd.Env = append(cmd.Env, "WIP_TEST_SCOPE="+value)
		if out, err := cmd.CombinedOutput(); err == nil || !bytes.Contains(out, []byte("invalid test ownership scope")) {
			t.Fatalf("scope %q: %s (%v)", value, out, err)
		}
	}
}

func TestIndependentServers(t *testing.T) {
	t.Parallel()
	first, a, one := isolated(t)
	second, b, two := isolated(t)
	if one == two {
		t.Fatal("duplicate ownership scope")
	}
	left, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}
	right, err := os.Stat(b)
	if err != nil || !os.SameFile(left, right) {
		t.Fatal("fixtures must share the compiled CLI")
	}
	run := func(home, binary, action string) string {
		return output(t, command(t, binary, home, home+"/data", action))
	}
	x, y := run(first, a, "server-start"), run(second, b, "server-start")
	if x == y || testOwner(t, one).Pid == testOwner(t, two).Pid {
		t.Fatal("fixtures shared a server")
	}
	run(first, a, "server-stop")
	if got := run(second, b, "server-state"); got != "running "+y {
		t.Fatal(got)
	}
	run(first, a, "server-start")
	run(second, b, "server-stop")
	if got := run(first, a, "server-state"); !strings.HasPrefix(got, "running ") {
		t.Fatal(got)
	}
}
