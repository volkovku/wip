package main_test

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestDashboard(t *testing.T) {
	home, binary, scope := isolated(t)
	config := filepath.Join(home, "config")
	passwordFile := filepath.Join(config, "wip", "dashboard-password")
	if err := os.MkdirAll(filepath.Dir(passwordFile), 0700); err != nil {
		t.Fatal(err)
	}
	cmd := func(args ...string) *exec.Cmd {
		c := command(t, binary, home, home+"/data", args...)
		c.Env = append(c.Env, "XDG_CONFIG_HOME="+config)
		return c
	}
	run := func(args ...string) string { return output(t, cmd(args...)) }
	start := func() string {
		started := run("server-start", "--json")
		testOwner(t, scope)
		var state struct{ Endpoint string }
		if err := json.Unmarshal([]byte(started), &state); err != nil || !strings.HasSuffix(state.Endpoint, "/rpc") {
			t.Fatalf("server-start: %q", started)
		}
		return strings.TrimSuffix(state.Endpoint, "/rpc")
	}
	create := func(project, issue string) string {
		return strings.TrimSpace(run("session-start", "--project-id", project, "--issue", issue, "--branch", "main", "--working-tree", "/missing"))
	}
	client := &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	defer client.CloseIdleConnections()
	relative := command(t, binary, home, home+"/data", "server-start")
	relative.Env = append(relative.Env, "XDG_CONFIG_HOME=config")
	if err := os.WriteFile(passwordFile, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := relative.CombinedOutput(); err == nil {
		testOwner(t, scope)
		t.Fatal("started with a relative configuration root")
	} else if !strings.Contains(string(out), "XDG_CONFIG_HOME") || run("server-state") != "stopped\n" {
		t.Fatalf("relative configuration: %q, %v", out, err)
	}
	if err := os.Remove(passwordFile); err != nil {
		t.Fatal(err)
	}
	origin := start()
	var password string
	request := func(path, user, pass string, edit func(*http.Request), want int) *http.Response {
		t.Helper()
		req, err := http.NewRequest("GET", origin+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if user != "" {
			req.SetBasicAuth(user, pass)
		}
		if edit != nil {
			edit(req)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { resp.Body.Close() })
		if resp.StatusCode != want || resp.Header.Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("%s: got %d, want %d", path, resp.StatusCode, want)
		}
		return resp
	}
	get := func(path string, want int) *http.Response {
		t.Helper()
		user := ""
		if password != "" {
			user = "wip"
		}
		return request(path, user, password, nil, want)
	}
	page := func() string {
		t.Helper()
		resp := get("/dashboard/", 200)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || !strings.Contains(resp.Header.Get("Cache-Control"), "no-store") || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatalf("index headers %v, error %v", resp.Header, err)
		}
		if password != "" && strings.Contains(string(body), password) {
			t.Fatal("password in page")
		}
		return string(body)
	}
	stream := func() (*http.Response, *bufio.Reader) {
		t.Helper()
		resp := get("/dashboard/events", 200)
		if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
			t.Fatal("missing event stream")
		}
		return resp, bufio.NewReader(resp.Body)
	}
	refresh := func(r *bufio.Reader) {
		t.Helper()
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			if line == "data: refresh\n" {
				if end, err := r.ReadString('\n'); end != "\n" || err != nil {
					t.Fatal("incomplete refresh")
				}
				return
			}
		}
	}
	if resp := get("/", 302); resp.Header.Get("Location") != "/dashboard/" {
		t.Fatal("wrong redirect")
	}
	if !strings.Contains(page(), "wip session-start") {
		t.Fatal("missing empty state")
	}
	for _, edit := range []func(*http.Request){
		func(r *http.Request) { r.Host = "localhost" },
		func(r *http.Request) { r.Header.Set("Origin", "http://example.org") },
		func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		func(r *http.Request) { r.Header.Set("Sec-Fetch-Dest", "iframe") },
	} {
		request("/dashboard/", "", "", edit, 403)
	}
	request("/dashboard/", "", "", func(r *http.Request) { r.Method = "POST" }, 405)
	request("/dashboard/", "", "", func(r *http.Request) { r.Header.Set("Origin", origin) }, 200)
	resp, live := stream()
	refresh(live)
	// Exercise the real HTTP deadline on the detached server.
	time.Sleep(5100 * time.Millisecond)
	first := create("z", "Old issue")
	refresh(live)
	if !strings.Contains(page(), first) {
		t.Fatal("missing committed session")
	}
	resp.Body.Close()
	second := create("z", "<img src=x>\nprivate details")
	third := create("A", "Other issue")
	body := page()
	for _, part := range []string{"A (1)", third, "z (2)", second, first} {
		at := strings.Index(body, part)
		if at < 0 {
			t.Fatalf("missing or out of order %q", part)
		}
		body = body[at+len(part):]
	}
	if strings.Contains(page(), "<img src=x>") || strings.Contains(page(), "private details") || !strings.Contains(page(), "&lt;img src=x&gt;") || !strings.Contains(page(), "main") || !strings.Contains(page(), "Open") {
		t.Fatal("incorrect session summary")
	}
	write := func(value string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(passwordFile, []byte(value), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("secret", 0600)
	if run("server-start") != origin+"/rpc\n" {
		t.Fatal("running instance changed")
	}
	page()
	run("server-stop")
	for _, value := range []string{"", " \r\n", "two\nlines", "a\tb", "a\x7f", "\xff", strings.Repeat("x", 4097)} {
		write(value, 0600)
		failure(t, cmd("server-start"), "dashboard-password")
		if run("server-state") != "stopped\n" {
			t.Fatal("invalid configuration started a server")
		}
	}
	if err := os.Chmod(passwordFile, 0640); err != nil {
		t.Fatal(err)
	}
	failure(t, cmd("server-start"), "dashboard-password")
	if err := os.Remove(passwordFile); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/dev/null", passwordFile); err != nil {
		t.Fatal(err)
	}
	failure(t, cmd("server-start"), "dashboard-password")
	if err := os.Remove(passwordFile); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(passwordFile, 0600); err != nil {
		t.Fatal(err)
	}
	failure(t, cmd("server-start"), "dashboard-password")
	if err := os.Remove(passwordFile); err != nil {
		t.Fatal(err)
	}
	password = " päss:word "
	write(password+"\r\n", 0600)
	origin = start()
	for _, path := range []string{"/dashboard/", "/dashboard/events", "/dashboard/index.js", "/dashboard/style.css"} {
		if resp := request(path, "", "", nil, 401); !strings.HasPrefix(resp.Header.Get("WWW-Authenticate"), "Basic ") {
			t.Fatal("missing Basic challenge")
		}
		request(path, "wip", strings.TrimSpace(password), nil, 401)
		request(path, "other", password, nil, 401)
	}
	for _, path := range []string{"/dashboard/index.js", "/dashboard/style.css"} {
		get(path, 200)
	}
	if !strings.Contains(page(), second) {
		t.Fatal("lost sessions on restart")
	}
	for _, browser := range []bool{false, true} {
		want := 401
		if browser {
			want = 403
		}
		request("/rpc", "wip", password, func(r *http.Request) {
			r.Method = "POST"
			r.Header.Set("Content-Type", "application/json")
			if browser {
				r.Header.Set("Sec-Fetch-Site", "same-origin")
			}
			r.Body = io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":9,"method":"server.stop","params":{}}`))
			r.ContentLength = -1
		}, want)
	}
	_, live = stream()
	refresh(live)
	fourth := create("A", "New issue")
	refresh(live)
	if !strings.Contains(page(), fourth) {
		t.Fatal("missing live session")
	}
	run("server-stop")
	if _, err := io.ReadAll(live); err != nil {
		t.Fatal(err)
	}
	password = strings.Repeat("x", 4096)
	write(password, 0600)
	origin = start()
	page()
	run("server-stop")
}
