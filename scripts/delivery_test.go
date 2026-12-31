//go:build linux

package scripts_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const sourceReport = `{"session_id":"fixture","revision":2,"review_id":9,"step_id":11,
"source":{"source_revision":"base","source_digest":"pair"},
"checks":[{"name":"Full verification","position":1,"event_id":6,"outcome":"passed"},
{"name":"Launch","position":2,"event_id":7,"outcome":"passed"}]}`

const permission = `{"session_id":"fixture","revision":2,"review_id":9,"source_digest":"pair",
"project":"allow","plan":"allow","consent":"granted","full_required":false,
"authorization_ref":"approved plan 2, section delivery","inspection_ref":"private comparison 42",
"full_check":{"name":"Full verification","event_id":6}}`

func deliveryFixture(t *testing.T) runner {
	r := fixture(t)
	for _, dir := range []string{"internal/server/libre/assets", "prefix/node_modules/puppeteer-core"} {
		if err := os.MkdirAll(filepath.Join(r.root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	r.write("internal/server/libre/assets/runtime.tar.gz", "runtime")
	r.write("prefix/node_modules/puppeteer-core/package.json", `{"version":"26.3.0"}`)
	r.write("bin/firefox", "#!/bin/bash\necho 'Mozilla Firefox fixture'\n")
	r.write("bin/libxul.so", "engine")
	r.write("bin/node", "#!/bin/bash\necho v26.15.1\n")
	r.write("bin/go", `#!/bin/bash
case "$1" in
  env) [[ $2 == GOWORK ]] || echo linux ;;
  mod) echo 'all modules verified' ;;
  list) echo 'example.org/dependency v1' ;;
  version) echo 'go version fixture' ;;
  *) exit 99 ;;
esac
`)
	r.write("scripts/dashboard.mjs", "fixture")
	r.write("go.mod", "module fixture\n")
	r.write("go.sum", "fixture")
	r.write(".gitignore", "internal/server/libre/assets/runtime.tar.gz\n/ignored\n")
	if out, err := exec.Command("git", "-C", r.root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, name := range []string{"go", "race", "vet", "build", "docs", "firefox", "offline", "embedded"} {
		r.write(name+".status", "0\n")
		r.write(name+".command", "run "+name)
	}
	r.write("report", sourceReport)
	r.write("policy", permission)
	t.Setenv("WIP_BROWSER_PREFIX", filepath.Join(r.root, "prefix"))
	t.Setenv("WIP_FIREFOX", filepath.Join(r.root, "bin/firefox"))
	return r
}

func (r runner) inputs() string {
	r.t.Helper()
	out, err := r.command("delivery-inputs.sh").Output()
	if err != nil {
		r.t.Fatalf("capture: %v", err)
	}
	return string(out)
}

func (r runner) sourceHistory() (string, string) {
	t := r.t
	inputs := r.inputs()
	for _, path := range []string{"verified", "source", "dest"} {
		r.write(path, inputs)
	}
	reference, err := r.command("delivery-result.sh", r.root, "verified").Output()
	if err != nil {
		t.Fatal(err)
	}
	r.write("bin/wip", `#!/bin/bash
set -eu
test "$*" = "session-history --session-id fixture --json"
cat history
`)
	history := `{"session_id":"fixture","events":[{"kind":"session-verify","event_id":6,"revision":2,
"check_report":{"revision":2,"name":"Full verification","outcome":"passed",
"source_revision":"base","source_digest":"pair","evidence":["` + r.root + `","` + strings.TrimSpace(string(reference)) + `"]}}]}`
	r.write("history", history)
	return history, strings.TrimSpace(string(reference))
}

func TestDeliveryPolicy(t *testing.T) {
	r := deliveryFixture(t)
	history, reference := r.sourceHistory()
	inputs := r.read(filepath.Join(r.root, "verified"))
	expect := func(want string) {
		t.Helper()
		out, err := r.command("delivery-policy.sh", "report", "policy", r.root, "verified", "source", "dest", "wip").CombinedOutput()
		var result struct {
			Decision, Reason string
			Reused           []struct {
				Check, Name, Outcome, Result string
				Event                        int `json:"event_id"`
			}
		}
		if err != nil || json.Unmarshal(out, &result) != nil || result.Decision != want || result.Reason == "" {
			t.Fatalf("want %s, got %s (%v)", want, out, err)
		}
		var names []string
		for _, pass := range result.Reused {
			if pass.Name != "Full verification" || pass.Event != 6 || pass.Outcome != "passed" || !strings.HasSuffix(pass.Result, "/"+pass.Check+".status") {
				t.Fatal(string(out))
			}
			names = append(names, pass.Check)
		}
		if want == "reduced" && strings.Join(names, ",") != "go,race,vet,firefox,offline,embedded" || want == "full" && len(names) != 0 {
			t.Fatal(string(out))
		}
	}
	expect("reduced")
	for _, change := range [][2]string{{r.root, "/other/logs"}, {strings.TrimSpace(string(reference)), "wrong-checksum"},
		{`"event_id":6`, `"event_id":7`}, {`"source_digest":"pair"`, `"source_digest":"old"`}} {
		r.write("history", strings.Replace(history, change[0], change[1], 1))
		expect("full")
	}
	r.write("history", history)
	r.write("go.command", "go test -run None")
	expect("full")
	r.write("go.command", "run go")
	for _, change := range [][2]string{
		{`"project":"allow"`, `"project":"full"`}, {`"plan":"allow"`, `"plan":"unknown"`},
		{`"consent":"granted"`, `"consent":"required"`}, {`"full_required":false`, `"full_required":true`},
		{`"inspection_ref"`, `"missing"`}, {`"event_id":6`, `"event_id":7`}, {`"revision":2`, `"revision":1`},
		{`"project"`, `"missing"`}, {`"plan"`, `"missing"`}, {`"full_required"`, `"missing"`},
	} {
		r.write("policy", strings.Replace(permission, change[0], change[1], 1))
		expect("full")
	}
	r.write("policy", permission)
	r.write("race.status", "1\n")
	expect("full")
	r.write("race.status", "0\n")
	for _, path := range []string{"source", "dest", "verified"} {
		r.write(path, "{}")
		expect("full")
		r.write(path, inputs)
	}
	for _, path := range []string{"internal/server/libre/assets/runtime.tar.gz", "bin/firefox", "bin/node",
		"prefix/node_modules/puppeteer-core/index.js", "scripts/verify.sh", "ignored"} {
		original, err := os.ReadFile(filepath.Join(r.root, path))
		r.write(path, string(original)+"\n# drift\n")
		r.write("dest", r.inputs())
		expect("full")
		if err == nil {
			r.write(path, string(original))
		} else if err := os.Remove(filepath.Join(r.root, path)); err != nil {
			t.Fatal(err)
		}
	}
	// An unrelated ignored file prevents reuse even when all three captures
	// are identical. The runtime identity remains available for comparison.
	r.write("ignored", "unclassified")
	r.sourceHistory()
	expect("full")
	var partial map[string]any
	if err := json.Unmarshal([]byte(r.inputs()), &partial); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"embedded", "deps", "tools", "browser", "puppeteer", "commands", "overrides"} {
		if digest, ok := partial[name].(string); !ok || len(digest) != 64 {
			t.Errorf("lost %s with extra ignored file: %v", name, partial)
		}
	}
	if err := os.Remove(filepath.Join(r.root, "ignored")); err != nil {
		t.Fatal(err)
	}
	r.sourceHistory()
	t.Setenv("GOFLAGS", "-tags=changed")
	r.write("source", r.inputs())
	r.write("dest", r.inputs())
	expect("full")
	r.write("bin/go", "#!/bin/bash\nexit 1\n")
	for _, path := range []string{"source", "dest", "verified"} {
		r.write(path, r.inputs())
	}
	expect("full")
}

func TestDeliveryRun(t *testing.T) {
	r := deliveryFixture(t)
	// Model the companion CLI as a public boundary. Its own tests cover
	// comparison against two real archives and the active delivery attempt.
	if err := os.MkdirAll(filepath.Join(r.root, "skills/scripts"), 0700); err != nil {
		t.Fatal(err)
	}
	r.write("skills/scripts/delivery-source.sh", `#!/bin/bash
if [[ -f edit ]]; then echo "Source changed" >&2; exit 1; fi
cat report
`)
	r.write("request", `{"checkouts":[{"name":"wip","source":"`+r.root+`","destination":"`+r.root+`"}]}`)
	r.write("bin/go", strings.Replace(r.read(filepath.Join(r.root, "bin/go")), `  *) exit 99 ;;`, `  build)
    test "$CGO_ENABLED" = 0 && test "$2" = -o && test "$4" = ./cmd/wip || exit 99
    cp release "$3" ;;
  test)
    for name in TestOfflineCommands TestDelivery; do echo "--- PASS: $name (0.01s)"; done
    echo "$*" >>"$TRACE" ;;
  *) exit 99 ;;`, 1))
	r.write("release", `#!/bin/bash
set -eu
echo "$*" >> "$TRACE"
case "$1" in
  --help) echo 'Available Commands: server-start project-list' ;;
  server-state) if [[ -f $0.live ]]; then echo 'running http://127.0.0.1:1234/rpc'; else echo stopped; fi ;;
  project-list)
    if [[ -f $0.live ]]; then echo '[]'; else echo 'wip server-start' >&2; exit 1; fi ;;
  server-start) [[ $MODE != launch ]] || exit 1; touch "$0.live"; echo http://127.0.0.1:1234/rpc ;;
  server-stop) rm "$0.live"; echo stopped ;;
  *) exit 99 ;;
esac
`)
	r.write("scripts/verify.sh", `echo full >> "$TRACE"; exit 1`)
	r.write("scripts/test-dashboard.sh", `
test -x "$1" && test "$2 $3 $4" = "--quick --case approval" || exit 99
echo "approval" >>"$TRACE"
echo 'Question history retained and explicit approval released revision 3'
echo 'PASS isolated Firefox dashboard'
if [[ $MODE == drift ]]; then touch edit; fi
`)
	r.sourceHistory()
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("TRACE", trace)
	run := func(mode string, code int) string {
		t.Helper()
		t.Setenv("MODE", mode)
		work, console := r.run("delivery.sh", code, r.root+"/skills", "wip", "request", "policy", r.root, "verified")
		if strings.Contains(console, "PASS destination checks") != (code == 0) {
			t.Fatal(console)
		}
		return work
	}
	failed := run("launch", 1)
	passed := run("retry", 0)
	if failed == passed || r.read(filepath.Join(failed, "status")) != "1\n" || r.read(filepath.Join(passed, "status")) != "0\n" {
		t.Fatal("lost prior launch failure")
	}
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--help\nserver-state\nproject-list --json\nserver-state\nserver-start\nserver-state\nproject-list --json\nserver-stop\nserver-state", "test -count=1", "approval"} {
		if !strings.Contains(string(data), want) || strings.Contains(string(data), "full") {
			t.Fatal(string(data))
		}
	}
	r.write("policy", strings.Replace(permission, `"full_required":false`, `"full_required":true`, 1))
	run("full", 1)
	if data, err := os.ReadFile(trace); err != nil || !strings.Contains(string(data), "full") {
		t.Fatal("skipped required suite")
	}
	r.write("policy", permission)
	run("drift", 1)
	if err := os.Remove(filepath.Join(r.root, "edit")); err != nil {
		t.Fatal(err)
	}
	// The browser probe stays unavailable. A successful full suite must
	// still be rejected if the ignored embedded archive changed under it.
	if err := os.Remove(filepath.Join(r.root, "bin/libxul.so")); err != nil {
		t.Fatal(err)
	}
	r.write("scripts/verify.sh", `if [[ $MODE == runtime ]]; then echo changed >internal/server/libre/assets/runtime.tar.gz; fi`)
	r.sourceHistory()
	for _, attempt := range []string{run("stable", 0), run("runtime", 1)} {
		if r.read(filepath.Join(attempt, "full.end")) == "" {
			t.Fatal("expected a successful full suite before comparison")
		}
	}
}
