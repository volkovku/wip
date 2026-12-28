//go:build linux && amd64

package scripts_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run this static test binary as a supervisor in a fresh Bubblewrap namespace.
// Only the supplied release binary, glibc and kernel files are visible to it.
func TestOfflineRelease(t *testing.T) {
	if os.Getenv("WIP_RELEASE") == "" {
		t.Skip("set WIP_RELEASE to an absolute release binary path")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if self != "/probe" {
		args := []string{"--unshare-all", "--die-with-parent", "--clearenv", "--proc", "/proc", "--dev", "/dev", "--dir", "/var/tmp", "--dir", "/home/test", "--chdir", "/home/test",
			"--ro-bind", os.Getenv("WIP_RELEASE"), "/wip", "--ro-bind", self, "/probe", "--setenv", "HOME", "/home/test", "--setenv", "WIP_RELEASE", "/wip", "--setenv", "XDG_RUNTIME_DIR", "/home/test/run", "--setenv", "TMPDIR", "/var/tmp", "--setenv", "GOTMPDIR", "/var/tmp"}
		for _, name := range []string{"ld-linux-x86-64.so.2", "libc.so.6", "libutil.so.1", "libm.so.6", "libdl.so.2", "libpthread.so.0", "librt.so.1"} {
			lib := filepath.Join("/lib64", name)
			args = append(args, "--ro-bind", lib, lib)
		}
		args = append(args, "/probe", "-test.run=^TestOfflineRelease$", "-test.v")
		cmd := exec.CommandContext(t.Context(), "bwrap", args...)
		out, err := cmd.CombinedOutput()
		t.Log(string(out))
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	interfaces, err := net.Interfaces()
	if err != nil || len(interfaces) != 1 || interfaces[0].Flags&net.FlagLoopback == 0 {
		t.Fatalf("expected only loopback, got %v, %v", interfaces, err)
	}
	if err := os.Mkdir(os.Getenv("XDG_RUNTIME_DIR"), 0700); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		data, err := exec.CommandContext(t.Context(), "/wip", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s (%v)", args, data, err)
		}
		return strings.TrimSpace(string(data))
	}
	for i, example := range []struct{ en, ru, fromEN, fromRU string }{
		{"The reader opens a new book.", "Вчера мы читали книгу о космосе.", "новую книгу", "book about space"},
		{"The children are playing in the garden.", "Мы живем в большом городе.", "в саду", "big city"},
	} {
		t.Run(fmt.Sprintf("start-%d", i+1), func(t *testing.T) {
			var info struct{ Endpoint string }
			if err := json.Unmarshal([]byte(run("server-start", "--json")), &info); err != nil {
				t.Fatal(err)
			}
			defer run("server-stop")
			origin := strings.TrimSuffix(info.Endpoint, "/rpc")
			for _, test := range []struct{ lang, text, want string }{{"ru", example.en, example.fromEN}, {"en", example.ru, example.fromRU}} {
				id := run("session-start", "--project-id", "offline", "--issue", "synthetic", "--branch", "demo", "--working-tree", "/absent")
				if err := os.WriteFile("plan.md", []byte("# "+test.text+"\n## Task 1 "+test.text+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
				run("plan-import", "plan.md", "--session-id", id)
				url := origin + "/dashboard/session/" + id + "/plan?revision=1"
				resp, err := http.Get(url)
				if err != nil {
					t.Fatal(err)
				}
				page, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil || !strings.Contains(string(page), "LibreTranslate") || !strings.Contains(string(page), test.text) {
					t.Fatalf("unexpected original: %s", page)
				}
				_, tail, _ := strings.Cut(string(page), "data-decision=\"")
				tag, _, _ := strings.Cut(tail, "\"")
				req, err := http.NewRequestWithContext(t.Context(), "POST", url, nil)
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Origin", origin)
				req.Header.Set("X-Wip-Translate", test.lang)
				req.Header.Set("X-Wip-Decision", tag)
				start := time.Now()
				resp, err = http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				data, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				var html string
				if err != nil || resp.StatusCode != 200 || json.Unmarshal(data, &html) != nil || !strings.Contains(html, test.want) {
					t.Fatalf("translation %d %q %v", resp.StatusCode, data, err)
				}
				t.Logf("target %s, %q, latency %s", test.lang, test.want, time.Since(start))
				if paths, err := filepath.Glob("/var/tmp/wip-translate-*"); err != nil || len(paths) > 0 {
					t.Fatalf("runtime leaked: %v %v", paths, err)
				}
			}
		})
	}
}
