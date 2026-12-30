//go:build linux

package scripts_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const passingEvents = `{"Action":"start","Package":"example/p"}
{"Action":"start","Package":"example/empty"}
{"Action":"run","Package":"example/p","Test":"TestSkip"}
{"Action":"skip","Package":"example/p","Test":"TestSkip","Elapsed":0}
{"Action":"skip","Package":"example/empty","Elapsed":0}
{"Action":"run","Package":"example/p","Test":"TestPass"}
{"Action":"pass","Package":"example/p","Test":"TestPass","Elapsed":0.01}
{"Action":"pass","Package":"example/p","Elapsed":0.02}
`

func events(count int) string {
	var stream strings.Builder
	stream.WriteString(strings.TrimSuffix(passingEvents, "{\"Action\":\"pass\",\"Package\":\"example/p\",\"Elapsed\":0.02}\n"))
	for i := 1; i < count; i++ {
		fmt.Fprintf(&stream, "{\"Action\":\"run\",\"Package\":\"example/p\",\"Test\":\"TestPass%d\"}\n", i)
		fmt.Fprintf(&stream, "{\"Action\":\"pass\",\"Package\":\"example/p\",\"Test\":\"TestPass%d\",\"Elapsed\":0.01}\n", i)
	}
	stream.WriteString("{\"Action\":\"pass\",\"Package\":\"example/p\",\"Elapsed\":0.02}\n")
	return stream.String()
}

const embeddedResults = `--- PASS: TestPlanTranslationOffline (0.00s)
    --- PASS: TestPlanTranslationOffline/ru (0.00s)
    --- PASS: TestPlanTranslationOffline/en (0.00s)
--- PASS: TestPlanTranslationOfflineLimits (0.00s)
    --- PASS: TestPlanTranslationOfflineLimits/input (0.00s)
    --- PASS: TestPlanTranslationOfflineLimits/output (0.00s)
    --- PASS: TestPlanTranslationOfflineLimits/many_sentences (0.00s)
--- PASS: TestPlanTranslationOfflineLegacyCache (0.00s)
`

type runner struct {
	t    *testing.T
	root string
}

func (r runner) write(path, content string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.root, path), []byte(content), 0700); err != nil {
		r.t.Fatal(err)
	}
}

func (r runner) read(path string) string {
	r.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		r.t.Fatal(err)
	}
	return string(data)
}

func fixture(t *testing.T) runner {
	t.Helper()
	r := runner{t, t.TempDir()}
	if err := os.Mkdir(filepath.Join(r.root, "scripts"), 0700); err != nil {
		t.Fatal(err)
	}
	scripts, err := filepath.Glob("*")
	if err != nil {
		t.Fatal(err)
	}
	for _, script := range scripts {
		if !strings.HasSuffix(script, ".sh") && !strings.HasSuffix(script, ".jq") {
			continue
		}
		source, err := os.ReadFile(script)
		if err != nil {
			t.Fatal(err)
		}
		r.write("scripts/"+script, string(source))
	}
	if err := os.Mkdir(filepath.Join(r.root, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	r.write("bin/bwrap", "#!/bin/bash\nwhile [[ $1 != -- ]]; do shift; done\nshift\nexec \"$@\"\n")
	r.write("bin/go", `#!/bin/bash
case "$1 $2" in
  'test -race') check=race ;;
  'test -count=1')
    if [[ $WIP_RELEASE ]]; then check=offline
    elif [[ $WIP_VERIFY_EMBEDDED ]]; then check=embedded
    else check=go
    fi ;;
  'build -p=2') check=build ;;
  'vet -p=2') check=vet ;;
  'version ') echo 'go version fixture'; exit ;;
  *) exit 99 ;;
esac
echo "$@" > arguments
exec bash "$check"
`)
	for _, check := range []string{"build", "vet", "scripts/check-docs.sh"} {
		r.write(check, "exit 0\n")
	}
	r.write("scripts/test-dashboard.sh", "echo 'PASS isolated Firefox dashboard'\necho resources > \"$WIP_BROWSER_RESOURCES\"\n")
	r.write("offline", "echo '--- PASS: TestOfflineRelease (0.00s)'\n")
	r.write("embedded", "cat <<'EOF'\n"+embeddedResults+"EOF\n")
	r.stream("go", passingEvents)
	r.stream("race", passingEvents)
	return r
}

func (r runner) stream(check, data string) {
	r.write(check+".events", data)
	r.write(check, "cat "+check+".events\n")
}

func (r runner) command(script string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(r.t.Context(), "bash", append([]string{"scripts/" + script}, args...)...)
	cmd.Dir = r.root
	cmd.Env = append(os.Environ(), "PATH="+r.root+"/bin:"+os.Getenv("PATH"), "TMPDIR=/var/tmp", "GOTMPDIR=/var/tmp", "WIP_RELEASE=", "WIP_VERIFY_EMBEDDED=")
	return cmd
}

func (r runner) result(console []byte, err error, code int) string {
	r.t.Helper()
	if err == nil && code != 0 || err != nil && err.(*exec.ExitError).ExitCode() != code {
		r.t.Errorf("expected exit %d, got %v\n%s", code, err, console)
	}
	line, _, _ := strings.Cut(string(console), "\n")
	work, ok := strings.CutPrefix(line, "Logs: ")
	if !ok || filepath.Dir(work) != "/var/tmp" || !strings.HasPrefix(filepath.Base(work), "wip-") {
		r.t.Fatalf("missing private logs: %q", line)
	}
	r.t.Cleanup(func() { os.RemoveAll(work) })
	if info, err := os.Stat(work); err != nil || info.Mode().Perm() != 0700 {
		r.t.Fatal("logs are not private")
	}
	return work
}

func (r runner) run(script string, code int, args ...string) (string, string) {
	r.t.Helper()
	out, err := r.command(script, args...).CombinedOutput()
	return r.result(out, err, code), string(out)
}

func (r runner) quiet(count int, console string) {
	r.t.Helper()
	cmd := exec.Command("wc", "-c")
	cmd.Stdin = strings.NewReader(console)
	size, err := cmd.Output()
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Logf("%d tests, %s console bytes\n%s", count, bytes.TrimSpace(size), console)
	if len(console) > 1024 || strings.Contains(console, "TestPass") || !strings.Contains(console, "PASS") || !strings.Contains(console, "1 skipped") {
		r.t.Error("expected bounded success and skip counts without test names")
	}
}

func TestVerifyCoverage(t *testing.T) {
	for _, count := range []int{1, 1000} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			r := fixture(t)
			for _, check := range []string{"go", "race"} {
				r.stream(check, events(count))
			}
			work, console := r.run("verify.sh", 0)
			r.quiet(count, console)
			for _, check := range []string{"go", "race"} {
				summary := r.read(filepath.Join(work, check+".summary"))
				if strings.Count(summary, "\tpass\t0.01\n") != count || !strings.Contains(summary, "example/p\tTestSkip\tskip\t0\n") || !strings.Contains(summary, "example/empty\tpackage\tskip\t0\n") {
					t.Error("missing test or package timings")
				}
				if r.read(filepath.Join(work, check+".log")) != events(count) {
					t.Error("raw events changed")
				}
			}
			for _, check := range []string{"go", "race", "build", "firefox", "offline", "embedded", "docs", "vet"} {
				for _, suffix := range []string{"command", "start", "end", "status", "resources", "log"} {
					file := filepath.Join(work, check+"."+suffix)
					if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0600 || suffix != "log" && info.Size() == 0 {
						t.Errorf("missing or unsafe evidence %s", file)
					}
				}
			}
		})
	}
	for _, test := range []struct{ name, check, data string }{
		{"unfinished test", "go", passingEvents + "{\"Action\":\"run\",\"Package\":\"example/q\",\"Test\":\"TestPending\"}\n{\"Action\":\"pass\",\"Package\":\"example/q\"}\n"},
		{"unfinished package", "race", passingEvents + "{\"Action\":\"start\",\"Package\":\"example/q\"}\n"},
		{"restarted package", "go", passingEvents + "{\"Action\":\"start\",\"Package\":\"example/p\"}\n"},
		{"failed event", "go", passingEvents + "{\"Action\":\"fail\",\"Package\":\"example/q\"}\n"},
		{"cached", "race", passingEvents + "{\"Action\":\"output\",\"Package\":\"example/p\",\"Output\":\"ok example/p (cached)\\n\"}\n"},
		{"empty", "go", ""},
		{"all skipped", "race", strings.ReplaceAll(passingEvents, "\"pass\",\"Package\":\"example/p\",\"Test\"", "\"skip\",\"Package\":\"example/p\",\"Test\"")},
		{"offline skipped", "offline", "echo '--- SKIP: TestOfflineRelease (0.00s)'\n"},
		{"embedded missing", "embedded", "cat <<'EOF'\n" + strings.Replace(embeddedResults, "Limits/many_sentences ", "Limits/many_sentences_more ", 1) + "EOF\n"},
		{"firefox missing", "firefox", "echo resources > \"$WIP_BROWSER_RESOURCES\"\n"},
		{"firefox resources", "firefox", "echo 'PASS isolated Firefox dashboard'\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := fixture(t)
			switch test.check {
			case "go", "race":
				r.stream(test.check, test.data)
			case "firefox":
				r.write("scripts/test-dashboard.sh", test.data)
			default:
				r.write(test.check, test.data)
			}
			work, console := r.run("verify.sh", 1)
			if !strings.Contains(console, test.check) || !strings.Contains(console, filepath.Join(work, test.check+".log")) {
				t.Error("missing failed check and evidence path")
			}
		})
	}
}

func requireText(t *testing.T, text string, expected ...string) {
	t.Helper()
	for _, part := range expected {
		if !strings.Contains(text, part) {
			t.Errorf("missing %q in %q", part, text)
		}
	}
}

func TestVerifyFailures(t *testing.T) {
	t.Run("concurrent", func(t *testing.T) {
		r := fixture(t)
		stream := `{"Action":"output","Package":"example/p","Test":"TestRead/a","Output":"=== RUN   TestRead/a\n"}
{"Action":"output","Package":"example/p","Test":"TestRead/a","Output":"starting work\n"}
{"Action":"output","Package":"example/q","Test":"TestRead/a","Output":"other package: wrong length\n"}
{"Action":"output","Package":"example/p","Test":"TestRead/b","Output":"--- FAIL: TestRead/b (0.00s)\nread.go:9: short input\n"}
{"Action":"output","Package":"example/p","Test":"TestRead/a","Output":"read.go:4: invalid header\nanother line\n"}
{"Action":"output","Package":"example/p","Test":"TestOK","Output":"unrelated success\n"}
{"Action":"pass","Package":"example/p","Test":"TestOK"}
{"Action":"fail","Package":"example/p","Test":"TestRead/a"}
{"Action":"fail","Package":"example/p","Test":"TestRead/b"}
{"Action":"output","Package":"example/p","Test":"TestRead","Output":"read_test.go:9: starting work\n"}
{"Action":"fail","Package":"example/p","Test":"TestRead"}
{"Action":"fail","Package":"example/p"}
{"Action":"fail","Package":"example/q","Test":"TestRead/a"}
{"Action":"fail","Package":"example/q"}
`
		r.stream("go", stream)
		r.stream("race", `{"Action":"build-output","ImportPath":"example/bad","Output":"# example/bad\n"}
{"Action":"build-output","ImportPath":"example/other","Output":"unrelated output\n"}
{"Action":"build-output","ImportPath":"example/bad","Output":"bad.go:12: undefined: value\n"}
{"Action":"build-fail","ImportPath":"example/bad"}
{"Action":"fail","Package":"example/client","FailedBuild":"example/bad"}
`)
		r.write("scripts/check-docs.sh", "echo 'docs: missing link' >&2\nexit 7\n")
		work, console := r.run("verify.sh", 1)
		requireText(t, console, "FAIL", "example/p/TestRead/a", "example/p/TestRead/b", "example/q/TestRead/a",
			"read.go:4: invalid header", "read.go:9: short input", "other package: wrong length",
			"example/bad", "bad.go:12: undefined: value", "docs: missing link", "exit 7")
		for _, check := range []string{"go", "race", "docs"} {
			requireText(t, console, filepath.Join(work, check+".log"))
		}
		if strings.Count(console, "example/p/TestRead") != 2 || strings.Contains(console, "unrelated") || strings.Contains(console, "starting work") {
			t.Errorf("redundant or unrelated diagnostics: %q", console)
		}
		if r.read(filepath.Join(work, "go.log")) != stream {
			t.Error("changed raw events")
		}
	})
	t.Run("own cause", func(t *testing.T) {
		r := fixture(t)
		r.stream("go", `{"Action":"output","Package":"p","Test":"TestParent/child","Output":"child.go:3: wrong value\n"}
{"Action":"fail","Package":"p","Test":"TestParent/child"}
{"Action":"output","Package":"p","Test":"TestParent","Output":"parent.go:8: cleanup failed\n"}
{"Action":"fail","Package":"p","Test":"TestParent"}
{"Action":"output","Package":"p","Output":"panic: package cleanup\n"}
{"Action":"fail","Package":"p"}
`)
		_, console := r.run("verify.sh", 1)
		requireText(t, console, "child.go:3: wrong value", "parent.go:8: cleanup failed", "panic: package cleanup")
	})
	t.Run("limits", func(t *testing.T) {
		r := fixture(t)
		var stream strings.Builder
		for i := 0; i < 5; i++ {
			name := fmt.Sprintf("TestRead/%d%s", i, strings.Repeat("x", 5000))
			fmt.Fprintf(&stream, "{\"Action\":\"output\",\"Package\":\"p\",\"Test\":%q,\"Output\":\"error %d: \\u001b[31m%s\\nsecond line\"}\n", name, i, strings.Repeat("y", 5000))
			fmt.Fprintf(&stream, "{\"Action\":\"fail\",\"Package\":\"p\",\"Test\":%q}\n", name)
		}
		r.stream("go", stream.String())
		r.write("vet", "echo 'another failure' >&2\nexit 2\n")
		work, console := r.run("verify.sh", 1)
		requireText(t, console, "error 0", "error 1", "error 2", "truncated", "2 omitted", "another failure", filepath.Join(work, "go.log"))
		if len(console) > 4096 || strings.Contains(console, "error 3") || strings.ContainsAny(console, "\x1b\r") {
			t.Errorf("unsafe or excessive diagnostics, %d bytes", len(console))
		}
	})
	t.Run("blocked and malformed", func(t *testing.T) {
		r := fixture(t)
		r.write("build", "echo 'compiler failure' >&2\nexit 12\n")
		r.write("go", "echo 'not JSON' >&2\nexit 17\n")
		r.write("vet", "exit 4\n")
		work, console := r.run("verify.sh", 1)
		requireText(t, console, "compiler failure", "not JSON", "empty", "blocked", "failed build")
		for check, code := range map[string]string{"build": "12", "go": "17", "vet": "4", "firefox": "125", "offline": "125"} {
			requireText(t, console, check+" exit "+code, filepath.Join(work, check+".log"))
			if got := strings.TrimSpace(r.read(filepath.Join(work, check+".status"))); got != code {
				t.Errorf("%s status %q, want %s", check, got, code)
			}
		}
	})
	t.Run("parser failure", func(t *testing.T) {
		r := fixture(t)
		r.write("bin/jq", "#!/bin/bash\necho 'parser broke' >&2\nexit 5\n")
		r.write("go", "echo 'broken stream'\nexit 19\n")
		work, console := r.run("verify.sh", 1)
		requireText(t, console, "go exit 19", "race exit 1", "parser", filepath.Join(work, "go.log"))
	})
}

func TestVerifyCancellation(t *testing.T) {
	t.Run("during parsing with failed events", func(t *testing.T) {
		r := fixture(t)
		r.stream("go", passingEvents+"{\"Action\":\"fail\",\"Package\":\"p\",\"Test\":\"TestBroken\"}\n")
		r.write("race", "sleep 5\n")
		r.write("build", "sleep 5\n")
		r.write("bin/jq", "#!/bin/bash\nif [[ ! -e signalled ]]; then touch signalled; kill -TERM \"$PPID\"; fi\nexec /usr/bin/jq \"$@\"\n")
		work, console := r.run("verify.sh", 143)
		requireText(t, console, "go exit 1", "p/TestBroken", filepath.Join(work, "go.log"), "cancelled")
		for file, want := range map[string]string{"go.exit": "0", "go.status": "1"} {
			if got := strings.TrimSpace(r.read(filepath.Join(work, file))); got != want {
				t.Errorf("%s = %q, want %s", file, got, want)
			}
		}
	})
	t.Run("during parsing", func(t *testing.T) {
		r := fixture(t)
		r.write("go", "echo 'original failure'\nexit 17\n")
		r.write("race", "sleep 5\n")
		r.write("build", "sleep 5\n")
		r.write("bin/jq", "#!/bin/bash\nif [[ ! -e signalled ]]; then touch signalled; kill -TERM \"$PPID\"; fi\nexit 1\n")
		work, console := r.run("verify.sh", 143)
		requireText(t, console, "go exit 17", "cancelled")
		for _, check := range []string{"go", "race", "vet", "docs", "build", "offline", "firefox", "embedded"} {
			path := filepath.Join(work, check+".log")
			requireText(t, console, path)
			if _, err := os.Stat(path); err != nil {
				t.Error(err)
			}
			want := "143"
			if check == "go" {
				want = "17"
			}
			if got := strings.TrimSpace(r.read(filepath.Join(work, check+".status"))); got != want {
				t.Errorf("%s status %q, want %s", check, got, want)
			}
		}
		if r.read(filepath.Join(work, "go.log")) != "original failure\n" {
			t.Error("completed log changed")
		}
	})
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(sig.String(), func(t *testing.T) {
			r := fixture(t)
			r.write("go", `trap 'touch stopped; exit 0' TERM
echo waiting
touch ready
while :; do sleep 0.1; done
`)
			r.write("vet", "touch vet-started\n")
			cmd := r.command("verify.sh")
			var console bytes.Buffer
			cmd.Stdout, cmd.Stderr = &console, &console
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			// A later check can only start once a slot opens.
			deadline := time.Now().Add(10 * time.Second)
			for {
				_, ready := os.Stat(filepath.Join(r.root, "ready"))
				_, started := os.Stat(filepath.Join(r.root, "vet-started"))
				if ready == nil && started == nil {
					break
				}
				if time.Now().After(deadline) {
					cmd.Process.Signal(syscall.SIGTERM)
					cmd.Wait()
					t.Fatal("fixture did not start")
				}
				time.Sleep(10 * time.Millisecond)
			}
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			code := 128 + int(sig)
			err := cmd.Wait()
			work := r.result(console.Bytes(), err, code)
			if _, err := os.Stat(filepath.Join(r.root, "stopped")); err != nil {
				t.Fatal("child did not receive termination")
			}
			requireText(t, console.String(), "cancelled", "go exit "+strconv.Itoa(code), filepath.Join(work, "go.log"))
			for _, check := range []string{"go", "race", "vet", "docs", "build", "offline", "firefox", "embedded"} {
				status := strings.TrimSpace(r.read(filepath.Join(work, check+".status")))
				if status != "0" && status != strconv.Itoa(code) {
					t.Errorf("%s status %q", check, status)
				}
				if status == "0" && strings.Contains(console.String(), check+" exit ") {
					t.Errorf("completed check %s marked cancelled", check)
				}
			}
		})
	}
}

func TestMeasureGo(t *testing.T) {
	t.Run("compiler before coverage gaps", func(t *testing.T) {
		r := fixture(t)
		r.write("go", "echo '{\"Action\":\"start\",\"Package\":\"p\"}'\necho '{\"Action\":\"run\",\"Package\":\"p\",\"Test\":\"TestPending\"}'\necho 'compile.go:4: undefined: missing' >&2\nexit 1\n")
		_, console := r.run("measure-go.sh", 1, "./...")
		requireText(t, console, "compile.go:4: undefined: missing", "1 omitted")
	})
	for _, count := range []int{1, 1000} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			r := fixture(t)
			r.stream("go", events(count))
			work, console := r.run("measure-go.sh", 0, "./...", "-run", "^TestPass")
			r.quiet(count, console)
			requireText(t, console, "go version fixture", "CPUs:", "wall=", "peak_rss=")
			requireText(t, r.read(filepath.Join(work, "summary")), "test\texample/p/TestPass\tpass\t0.01\n", "package\texample/p\tpass\t0.02\n")
			if strings.Count(r.read(filepath.Join(work, "summary")), "\tpass\t0.01\n") != count || r.read(filepath.Join(work, "events.json")) != events(count) {
				t.Error("missing or changed test evidence")
			}
			if r.read(filepath.Join(work, "diagnostics")) != "" || r.read(filepath.Join(work, "resources")) == "" {
				t.Error("missing resource or diagnostic evidence")
			}
		})
	}
	t.Run("expectations", func(t *testing.T) {
		r := fixture(t)
		stream := passingEvents + `{"Action":"start","Package":"example/p/other"}
{"Action":"run","Package":"example/p/other","Test":"TestPass/part/one"}
{"Action":"pass","Package":"example/p/other","Test":"TestPass/part/one"}
{"Action":"pass","Package":"example/p/other"}
`
		r.stream("go", stream)
		r.run("measure-go.sh", 0, "--expect", "example/p:TestPass", "--expect", "example/p/other:TestPass/part/one", "./...")
		if got := r.read(filepath.Join(r.root, "arguments")); got != "test -count=1 -json ./...\n" {
			t.Errorf("unexpected arguments: %q", got)
		}
		for _, missing := range []string{"example/p:package", "example/p:TestSkip", "example/p:TestPass/part/one", "example/p/other:TestPass", "example/p/other:TestPass/part", "example/p:TestAbsent"} {
			work, console := r.run("measure-go.sh", 1, "--expect", "example/p:TestPass", "--expect", missing, "./...")
			requireText(t, console, missing, filepath.Join(work, "events.json"))
		}
	})
	t.Run("invalid", func(t *testing.T) {
		r := fixture(t)
		for _, args := range [][]string{{"--expect"}, {"--expect", "p"}, {"--expect", ":Test"}, {"--expect", "p:"}, {"--expect", "p:Test:extra"}, {"--expect", "p:Test\nOther"}} {
			cmd := r.command("measure-go.sh", args...)
			if out, err := cmd.CombinedOutput(); err == nil {
				t.Errorf("accepted invalid %q: %q", args, out)
			}
		}
	})
	for _, test := range []struct{ name, data string }{
		{"no matches", "{\"Action\":\"pass\",\"Package\":\"example/p\"}\n"},
		{"restarted package", passingEvents + "{\"Action\":\"start\",\"Package\":\"example/p\"}\n"},
		{"cached", passingEvents + "{\"Action\":\"output\",\"Package\":\"example/p\",\"Output\":\"ok example/p (cached)\\n\"}\n"},
		{"truncated", passingEvents + "{\"Action\":\"run\""},
		{"pending", passingEvents + "{\"Action\":\"run\",\"Package\":\"example/q\",\"Test\":\"TestPending\"}\n"},
		{"failure", passingEvents + "{\"Action\":\"fail\",\"Package\":\"example/q\"}\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := fixture(t)
			r.stream("go", test.data)
			work, console := r.run("measure-go.sh", 1, "./...")
			requireText(t, console, "FAIL", filepath.Join(work, "events.json"))
		})
	}
	t.Run("stderr and invalid JSON", func(t *testing.T) {
		r := fixture(t)
		r.write("go", "echo 'bad JSON'\necho 'compile.go:4: undefined: missing' >&2\nexit 13\n")
		work, console := r.run("measure-go.sh", 13, "./...")
		requireText(t, console, "compile.go:4: undefined: missing", filepath.Join(work, "diagnostics"))
		if r.read(filepath.Join(work, "events.json")) != "bad JSON\n" || r.read(filepath.Join(work, "diagnostics")) != "compile.go:4: undefined: missing\n" {
			t.Error("raw streams changed")
		}
	})
}

func TestGoEventLifecycle(t *testing.T) {
	const start = `{"Action":"start","Package":"example/p"}` + "\n"
	const run = `{"Action":"run","Package":"example/p","Test":"TestPass"}` + "\n"
	const pass = `{"Action":"pass","Package":"example/p","Test":"TestPass"}` + "\n"
	const finish = `{"Action":"pass","Package":"example/p"}` + "\n"
	const valid = start + run + pass + finish
	for _, tc := range []struct {
		name, stream, diagnostic string
	}{
		{"terminal events only", pass + finish, "unmatched test finish"},
		{"missing package start", run + pass + finish, "missing package start"},
		{"missing test start", start + pass + finish, "unmatched test finish"},
		{"unfinished restart", start + run + pass + valid, "unfinished package"},
		{"duplicate test finish", start + run + pass + pass + finish, "unmatched test finish"},
		{"duplicate package finish", valid + finish, "unmatched package finish"},
		{"finish before test", start + run + finish + pass, "unfinished test"},
		{"unfinished test across attempts", start + run + finish + start + pass + finish, "unfinished test"},
		{"test outside attempt", valid + run + pass + finish, "missing package start"},
		{"duplicate run", start + run + run + pass + pass + finish, "unfinished test"},
		{"repeat test", start + run + pass + run + pass + finish, ""},
		{"repeat package", valid + valid, ""},
		{"interleaved", passingEvents, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := fixture(t)
			r.stream("go", tc.stream)
			status := 0
			if tc.diagnostic != "" {
				status = 1
			}
			work, console := r.run("measure-go.sh", status, "--expect", "example/p:TestPass", "./...")
			if tc.diagnostic != "" {
				requireText(t, console, tc.diagnostic)
			}
			if r.read(filepath.Join(work, "events.json")) != tc.stream {
				t.Fatal("changed focused stream")
			}
			work, console = r.run("verify.sh", status)
			if tc.diagnostic != "" {
				requireText(t, console, tc.diagnostic)
			}
			if r.read(filepath.Join(work, "go.log")) != tc.stream {
				t.Fatal("changed full stream")
			}
		})
	}
}
