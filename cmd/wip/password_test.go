package main_test

import (
	"bytes"
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/volkovku/wip/internal/server/dashboard"
	"golang.org/x/sys/unix"
)

func passwordCommand(t *testing.T, binary string, args ...string) *exec.Cmd {
	t.Helper()
	home := filepath.Dir(binary)
	cmd := command(t, binary, home, home+"/data", args...)
	cmd.Env = append(cmd.Env, "XDG_CONFIG_HOME="+home+"/config")
	return cmd
}

func rejectPassword(t *testing.T, cmd *exec.Cmd, code int) {
	t.Helper()
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	out, err := cmd.Output()
	if err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code || len(out) != 0 || diagnostics.Len() == 0 || strings.Contains(diagnostics.String(), "private-input") || strings.Contains(diagnostics.String(), "$argon2id$") {
		t.Fatalf("%s: wrong exit or unsafe output", cmd.Args[1])
	}
}

func TestPasswordLimits(t *testing.T) {
	t.Parallel()
	home, binary, _ := isolated(t)
	dir := home + "/config/wip"
	path := dir + "/dashboard-password"
	set := func(value string) *exec.Cmd {
		cmd := passwordCommand(t, binary, "password-set", "--stdin", "--json")
		cmd.Stdin = strings.NewReader(value)
		return cmd
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, line := range []string{"x", "private-input\n", strings.Repeat("é", 2048) + "\r\n"} {
		if output(t, set(line)) != "{\"enabled\":true}\n" {
			t.Fatal("missing confirmation")
		}
	}
	masked := set("private-input")
	masked.Path = "/bin/sh"
	masked.Args = []string{"sh", "-c", "umask 0777; exec ./wip password-set --stdin --json"}
	output(t, masked)
	info, err := os.Stat(path)
	check(err)
	if info.Mode() != 0600 {
		t.Fatal("restrictive umask changed verifier permissions")
	}
	info, err = os.Stat(dir)
	check(err)
	if info.Mode().Perm() != 0700 {
		t.Fatal("directory permissions")
	}
	original, err := os.ReadFile(path)
	check(err)
	for _, line := range []string{"", " \u00a0\n", "private-input\nsecond", "private-input\r", "private-input\t", "private-input\u0085", "private-input\x00", "private-input\xff", strings.Repeat("é", 2048) + "x\r\n", strings.Repeat("x", 4097) + "\n", strings.Repeat("x", 1<<20)} {
		rejectPassword(t, set(line), 1)
	}
	fail := set("private-input")
	// Force a write failure after the private sibling has been created.
	fail.Path = "/bin/sh"
	fail.Args = []string{"sh", "-c", "trap '' XFSZ; ulimit -f 0; exec ./wip password-set --stdin"}
	rejectPassword(t, fail, 1)
	current, err := os.ReadFile(path)
	check(err)
	entries, err := os.ReadDir(dir)
	check(err)
	if !bytes.Equal(original, current) || len(entries) != 1 {
		t.Fatal("failed write changed protection or left a temporary file")
	}
	startupFailure := func() {
		t.Helper()
		cmd := passwordCommand(t, binary, "server-start")
		if err := cmd.Run(); err == nil {
			t.Fatal("started with unsafe configuration")
		}
	}
	for _, record := range []string{
		strings.Replace(string(original), "v=19", "v=16", 1),
		strings.Replace(string(original), "19456", "999999999", 1),
		strings.Replace(string(original), "t=2", "t=9", 1),
		strings.Replace(string(original), "p=1", "p=2", 1),
		string(original[:len(original)-1]), string(original) + "=", string(original) + "\n" + string(original),
		strings.Replace(string(original), "m=19456,t=2,p=1", "m=19456,p=1,t=2", 1),
		string(original[:len(original)-1]) + "B", strings.Repeat("x", 1<<20),
	} {
		check(os.WriteFile(path, []byte(record), 0600))
		startupFailure()
	}
	check(os.WriteFile(path, original, 0600))
	check(os.Chmod(path, 0640))
	rejectPassword(t, set("private-input"), 1)
	startupFailure()
	check(os.Chmod(path, 0600))
	check(os.Chmod(dir, 0720))
	rejectPassword(t, set("private-input"), 1)
	startupFailure()
	check(os.Chmod(dir, 0700))
	check(os.Rename(dir, dir+".old"))
	check(os.Symlink(dir+".old", dir))
	rejectPassword(t, set("private-input"), 1)
	startupFailure()
	check(os.Remove(dir))
	check(os.Rename(dir+".old", dir))
	check(os.Remove(path))
	check(os.Symlink("/dev/null", path))
	rejectPassword(t, set("private-input"), 1)
	check(os.Remove(path))
	check(unix.Mkfifo(path, 0600))
	rejectPassword(t, set("private-input"), 1)
	rel := set("private-input")
	rel.Env = append(rel.Env, "XDG_CONFIG_HOME=relative")
	rejectPassword(t, rel, 1)
}

func TestPasswordCancellation(t *testing.T) {
	home, binary, _ := isolated(t)
	set := passwordCommand(t, binary, "password-set", "--stdin")
	set.Stdin = strings.NewReader("private-input")
	output(t, set)
	t.Setenv("XDG_CONFIG_HOME", home+"/config")
	view, err := dashboard.New("localhost", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req := httptest.NewRequestWithContext(ctx, "GET", "http://localhost/dashboard/index.js", nil)
	req.SetBasicAuth("wip", "private-input")
	resp := httptest.NewRecorder()
	view.ServeHTTP(resp, req)
	if resp.Code == 200 || strings.Contains(resp.Body.String(), "private-input") {
		t.Fatal("served a cancelled request")
	}
}

func TestPasswordOffline(t *testing.T) {
	t.Parallel()
	home, binary, _ := isolated(t)
	dir := home + "/config/wip"
	path := dir + "/dashboard-password"
	run := func(want string, args ...string) {
		t.Helper()
		if output(t, passwordCommand(t, binary, args...)) != want {
			t.Fatal("wrong saved password report")
		}
	}
	const disabled = "Dashboard password disabled.\n"
	const off = "{\"enabled\":false}\n"
	run(disabled, "password-status")
	run(off, "password-status", "--json")
	run(disabled+"Restart a running server to apply.\n", "password-clear")
	run(off, "password-clear", "--json")
	if _, err := os.Stat(home + "/config"); !os.IsNotExist(err) {
		t.Fatal("created a config directory")
	}
	if err := os.Mkdir(home+"/config", 0700); err != nil {
		t.Fatal(err)
	}
	masked := passwordCommand(t, binary, "password-set", "--stdin")
	masked.Path = "/bin/sh"
	masked.Args = []string{"sh", "-c", "umask 0777; exec ./wip password-set --stdin"}
	masked.Stdin = strings.NewReader("private-input")
	output(t, masked)
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("expected a usable 0700 directory")
	}
	for _, flags := range [][]string{{"-hh=false"}, {"--help", "-hh=false"}} {
		rejectPassword(t, passwordCommand(t, binary, append([]string{"password-clear"}, flags...)...), 2)
	}
	run("Dashboard password enabled.\n", "password-status")
	run("{\"enabled\":true}\n", "password-status", "--json")
	run(off, "password-clear", "--json")
	run(disabled, "password-status")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("password remains")
	}
	if err := os.WriteFile(path, []byte("private-input"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"password-status"}, {"password-status", "--json"}} {
		cmd := passwordCommand(t, binary, args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err == nil || cmd.ProcessState.ExitCode() != 1 || len(out) != 0 || !strings.Contains(stderr.String(), "wip password-set") || strings.Contains(stderr.String(), "private-input") {
			t.Fatal("missing or unsafe configuration message")
		}
	}
	run(off, "password-clear", "--json")
	if err := os.Symlink("/dev/null", path); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"password-status", "password-clear"} {
		rejectPassword(t, passwordCommand(t, binary, name), 1)
		rel := passwordCommand(t, binary, name)
		rel.Env = append(rel.Env, "XDG_CONFIG_HOME=relative")
		rejectPassword(t, rel, 1)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("removed symlink")
	}
	for _, sub := range []string{"runtime", "data"} {
		if _, err := os.Stat(home + "/" + sub); !os.IsNotExist(err) {
			t.Fatal("local command touched service files")
		}
	}
}

func TestPasswordFreshRoots(t *testing.T) {
	t.Parallel()
	home, binary, _ := isolated(t)
	parent := home + "/parent"
	if err := os.Mkdir(parent, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(parent, home+"/linked"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, root string }{
		{"default", home + "/.config"},
		{"explicit", home + "/linked/xdg"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			set := func() *exec.Cmd {
				cmd := command(t, binary, home, home+"/data", "password-set", "--stdin")
				if tc.name == "explicit" {
					cmd.Env = append(cmd.Env, "XDG_CONFIG_HOME="+tc.root)
				}
				cmd.Stdin = strings.NewReader("private-input")
				return cmd
			}
			first := set()
			first.Path = "/bin/sh"
			first.Args = []string{"sh", "-c", "umask 0777; exec ./wip password-set --stdin"}
			output(t, first)
			for path, mode := range map[string]os.FileMode{tc.root: 0700, tc.root + "/wip": 0700, tc.root + "/wip/dashboard-password": 0600, parent: 0750} {
				info, err := os.Stat(path)
				if err != nil || info.Mode().Perm() != mode {
					t.Fatalf("wrong permissions on %s", path)
				}
			}
			if target, err := os.Readlink(home + "/linked"); err != nil || target != parent {
				t.Fatal("changed parent symlink")
			}
			output(t, set())
		})
	}
}

// Pause each request at its final cancellation check before verification.
// Only the HTTP request context and response are visible to the test.
type gatedRequestContext struct {
	context.Context
	release <-chan struct{}
	checks  int
}

func (ctx *gatedRequestContext) Err() error {
	ctx.checks++
	if ctx.checks == 2 {
		<-ctx.release
	}
	return ctx.Context.Err()
}

func TestPasswordWaitingCancellation(t *testing.T) {
	home, binary, _ := isolated(t)
	set := passwordCommand(t, binary, "password-set", "--stdin")
	set.Stdin = strings.NewReader("private-input")
	output(t, set)
	t.Setenv("XDG_CONFIG_HOME", home+"/config")
	synctest.Test(t, func(t *testing.T) {
		view, err := dashboard.New("localhost", nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		request := func(ctx context.Context) *httptest.ResponseRecorder {
			req := httptest.NewRequestWithContext(ctx, "GET", "http://localhost/dashboard/index.js", nil)
			req.SetBasicAuth("wip", "private-input")
			resp := httptest.NewRecorder()
			view.ServeHTTP(resp, req)
			return resp
		}
		release := make(chan struct{})
		var active [2]*httptest.ResponseRecorder
		var held [2]*gatedRequestContext
		for i := range active {
			held[i] = &gatedRequestContext{Context: t.Context(), release: release}
			go func() { active[i] = request(held[i]) }()
		}
		synctest.Wait()
		for _, ctx := range held {
			if ctx.checks != 2 {
				close(release)
				t.Fatal("request did not reach verification")
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		var waiting *httptest.ResponseRecorder
		go func() { waiting = request(ctx) }()
		synctest.Wait()
		if waiting != nil {
			cancel()
			close(release)
			t.Fatal("third request started before a slot was free")
		}
		cancel()
		synctest.Wait()
		if waiting == nil || waiting.Code != 401 {
			close(release)
			t.Fatal("cancelled request did not finish while both slots were held")
		}
		close(release)
		synctest.Wait()
		for _, resp := range active {
			if resp == nil || resp.Code != 200 {
				t.Fatal("active request failed")
			}
		}
		if request(t.Context()).Code != 200 {
			t.Fatal("authentication did not recover")
		}
	})
}
