package cli_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/volkovku/wip/internal/cli"
)

type result struct {
	code           int
	stdout, stderr string
	calls          []cli.Operation
}

func invoke(args ...string) result {
	var out, diagnostics bytes.Buffer
	var calls []cli.Operation
	code := cli.Run(args, &out, &diagnostics, func(op cli.Operation) error {
		calls = append(calls, op)
		return nil
	})
	return result{code, out.String(), diagnostics.String(), calls}
}

func TestLocalHelpAndState(t *testing.T) {
	help := invoke("--help")
	if help.code != 0 || !strings.Contains(help.stdout, "server-state") || help.stderr != "" || len(help.calls) != 0 {
		t.Fatalf("help: %+v", help)
	}
	if empty := invoke(); empty.stdout != help.stdout || empty.code != 0 || empty.stderr != "" || len(empty.calls) != 0 {
		t.Fatalf("no arguments: %+v", empty)
	}
	if bad := invoke("server-state", "--unknown"); bad.code != 2 || bad.stdout != "" || !strings.Contains(bad.stderr, "--unknown") || len(bad.calls) != 0 {
		t.Fatalf("unknown flag: %+v", bad)
	}
	got := invoke("server-state", "--json")
	want := cli.Operation{Command: "server-state", Method: "server.state", JSON: true}
	if got.code != 0 || got.stderr != "" || got.stdout != "" || len(got.calls) != 1 || got.calls[0] != want {
		t.Fatalf("server-state: %+v", got)
	}
}

func checkCall(t *testing.T, want cli.Operation, args ...string) {
	t.Helper()
	got := invoke(args...)
	if got.code != 0 || got.stdout != "" || got.stderr != "" || len(got.calls) != 1 || got.calls[0] != want {
		t.Errorf("%q: got %+v, want one call %+v", args, got, want)
	}
}

func checkUsageError(t *testing.T, args ...string) {
	t.Helper()
	got := invoke(args...)
	if got.code != 2 || got.stdout != "" || got.stderr == "" || len(got.calls) != 0 {
		t.Errorf("%q: got %+v, want usage error only", args, got)
	}
}

func TestLifecycleAndDiscovery(t *testing.T) {
	checkCall(t, cli.Operation{Command: "server-start"}, "server-start")
	checkCall(t, cli.Operation{Command: "server-state", Method: "server.state"}, "server-state")
	stop := cli.Operation{Command: "server-stop", Method: "server.stop"}
	checkCall(t, stop, "server-stop")
	checkCall(t, stop, "servser-stop")
	checkCall(t, cli.Operation{Command: "project-list", Method: "project.list"}, "project-list")
	checkCall(t, cli.Operation{Command: "session-list", Method: "session.list", ProjectID: "ader", JSON: true}, "session-list", "--project-id", "ader", "--json")
	checkCall(t, cli.Operation{Command: "session-list", Method: "session.list"}, "session-list")
	checkCall(t, cli.Operation{Command: "session-list", Method: "session.list", ProjectID: " ader "}, "session-list", "--project-id= ader ")

	for _, name := range []string{"server-start", "server-state", "server-stop", "project-list", "session-list"} {
		checkUsageError(t, name, "--session-id", "test")
		checkUsageError(t, name, "extra")
		if name != "session-list" {
			checkUsageError(t, name, "--project-id", "ader")
		}
	}
	checkUsageError(t, "session-list", "--project-id=")
	checkUsageError(t, "session-list", "--project-id", " \t ")
	checkUsageError(t, "--project-id=ader", "session-list")
}

func TestSessionStart(t *testing.T) {
	want := cli.Operation{
		Command: "session-start", Method: "session.start", ProjectID: "ader",
		Issue: "Preserve link selection across resize", Branch: "issue/link-navigation", WorkingTree: "/src/ader-links",
	}
	flags := []string{"--project-id", want.ProjectID, "--issue", want.Issue, "--branch", want.Branch, "--working-tree", want.WorkingTree}
	for _, name := range []string{"session-start", "start-session"} {
		checkCall(t, want, append([]string{name}, flags...)...)
		for i := 0; i < len(flags); i += 2 {
			missing := append([]string{name}, flags[:i]...)
			checkUsageError(t, append(missing, flags[i+2:]...)...)
			for _, blank := range []string{"", " \t "} {
				args := append([]string{name}, flags...)
				args[i+2] = blank
				checkUsageError(t, args...)
			}
		}
	}
	checkUsageError(t, append([]string{"session-start", "--session-id", "test"}, flags...)...)
}

func TestInertSessionInputs(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer server.Close()
	tree := filepath.Join(t.TempDir(), "missing")
	for _, issue := range []string{server.URL, "./missing-issue.md"} {
		want := cli.Operation{Command: "session-start", Method: "session.start", ProjectID: " ader ", Issue: issue, Branch: " feature ", WorkingTree: tree}
		checkCall(t, want, "session-start", "--project-id", " ader ", "--issue", issue, "--branch", " feature ", "--working-tree", tree)
	}
	if requests.Load() != 0 {
		t.Error("the CLI fetched the issue URL")
	}
}

func TestSessionStatus(t *testing.T) {
	const id = "51a935b3-1f24-4832-92e4-712ce2504917"
	checkCall(t, cli.Operation{Command: "session-status", Method: "session.status", SessionID: id}, "session-status", "--session-id", id)
	checkUsageError(t, "session-status")
	for _, invalid := range []string{"", " \t ", "malformed"} {
		checkUsageError(t, "session-status", "--session-id", invalid)
	}
	checkUsageError(t, "session-status", "--session-id", id, "--project-id", "ader")
}

func TestCanonicalHelp(t *testing.T) {
	help := invoke("--help")
	if strings.Contains(help.stdout, "pending") {
		t.Errorf("stale execution warning: %q", help.stdout)
	}
	var commands []string
	_, list, ok := strings.Cut(help.stdout, "Available Commands:\n")
	if !ok {
		t.Fatalf("missing command list: %q", help.stdout)
	}
	for _, line := range strings.Split(list, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			break
		}
		commands = append(commands, fields[0])
	}
	want := []string{
		"check-add", "check-batch", "check-delete", "check-edit", "check-list",
		"checkpoint-patch", "checkpoint-set", "checkpoint-show", "comment-add",
		"correction-add", "correction-check",
		"criterion-add", "criterion-delete", "criterion-edit", "criterion-list", "criterion-map",
		"decision-add", "dependency-add", "dependency-list", "dependency-remove",
		"example-add", "example-delete", "example-edit", "example-list",
		"password-clear", "password-set", "password-status",
		"plan-approve", "plan-discard", "plan-draft", "plan-edit", "plan-export",
		"plan-import", "plan-preview", "plan-reject", "plan-show", "plan-validate", "plan-wait",
		"project-list",
		"requirement-add", "requirement-delete", "requirement-edit", "requirement-list",
		"server-start", "server-state", "server-stop",
		"session-context", "session-export", "session-finish", "session-history", "session-list", "session-next",
		"session-pause", "session-resume", "session-review", "session-start",
		"session-stats", "session-status", "session-verify", "step-finish", "step-start",
		"task-add", "task-block", "task-check", "task-delete", "task-done",
		"task-edit", "task-handoff", "task-list", "task-move",
		"task-reopen", "task-review", "task-show", "task-start", "task-unblock",
		"usage-add", "usage-list", "usage-summary",
	}
	if !slices.Equal(commands, want) {
		t.Errorf("commands: %q", commands)
	}
	for _, name := range want {
		got := invoke(name, "--help")
		if got.code != 0 || got.stderr != "" || len(got.calls) != 0 || !strings.Contains(got.stdout, "wip "+name) || !strings.Contains(got.stdout, "--json") || strings.Contains(got.stdout, "pending") {
			t.Errorf("%s help: %+v", name, got)
		}
	}
	for alias, name := range map[string]string{"servser-stop": "server-stop", "start-session": "session-start"} {
		canonical := invoke(name, "--help")
		if strings.Contains(canonical.stdout, alias) || invoke(alias, "--help").stdout != canonical.stdout || invoke("help", alias).stdout != canonical.stdout {
			t.Errorf("help should use only %s: %q", name, canonical.stdout)
		}
	}
}

func TestCanonicalErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		hint string
	}{
		{[]string{"server-stte", "--json"}, "server-state"},
		{[]string{"start-session", "--json"}, "wip session-start --help"},
		{[]string{"servser-stop", "extra", "--json"}, "wip server-stop --help"},
		{[]string{"session-status", "--json"}, "wip session-status --help"},
		{[]string{"session-list", "--json", "--project-id="}, "wip session-list --help"},
		{[]string{"project-list", "--json", "--issue=value"}, "wip project-list --help"},
		{[]string{""}, "wip --help"},
		{[]string{"help", ""}, "wip --help"},
		{[]string{"help", "-test.v"}, "wip --help"},
		{[]string{"help", "unknown"}, "wip --help"},
		{[]string{"completion"}, "wip --help"},
		{[]string{"__complete", ""}, "wip --help"},
		{[]string{"__completeNoDesc", "session"}, "wip --help"},
		{[]string{"--json", "server-start"}, "wip --help"},
		{[]string{"server-state", "-test.verbose"}, "wip server-state --help"},
	} {
		got := invoke(tc.args...)
		if got.code != 2 || got.stdout != "" || len(got.calls) != 0 || !strings.Contains(got.stderr, tc.hint) || strings.Contains(got.stderr, "start-session") || strings.Contains(got.stderr, "servser-stop") {
			t.Errorf("%q: %+v", tc.args, got)
		}
	}
}

func TestNilArgsAreLocal(t *testing.T) {
	saved := os.Args
	t.Cleanup(func() { os.Args = saved })
	os.Args = []string{"wip", "server-state"}
	got := invoke()
	if got.code != 0 || got.stdout != invoke("--help").stdout || got.stderr != "" || len(got.calls) != 0 {
		t.Errorf("nil args: %+v", got)
	}
}

func TestHelpArgumentStructure(t *testing.T) {
	for _, flag := range []string{"--help", "-h"} {
		checkUsageError(t, "server-state", "extra", flag)
		checkUsageError(t, "server-state", "-test.verbose", flag)
		checkUsageError(t, flag, "--json", "server-state")
		checkUsageError(t, "help", "invalid", flag)
		checkUsageError(t, "help", "session-start", "extra", flag)
		checkUsageError(t, "session-start", flag, "--bad")
		for _, args := range [][]string{{flag}, {"session-start", flag}, {"start-session", flag}, {"session-start", "--issue", "-test.verbose", flag}} {
			got := invoke(args...)
			if got.code != 0 || got.stdout == "" || got.stderr != "" || len(got.calls) != 0 {
				t.Errorf("%q: got %+v, want help only", args, got)
			}
		}
	}
	const issue = "-test.verbose"
	checkCall(t, cli.Operation{Command: "session-start", Method: "session.start", ProjectID: "ader", Issue: issue, Branch: "main", WorkingTree: "/src/ader"}, "session-start", "--project-id", "ader", "--issue", issue, "--branch", "main", "--working-tree", "/src/ader")
}

func TestStepUsage(t *testing.T) {
	const id = "51a935b3-1f24-4832-92e4-712ce2504917"
	for cmd, position := range map[string]string{"step-start": "<name>", "step-finish": "<step_id>"} {
		help := invoke(cmd, "--help")
		if help.code != 0 || !strings.Contains(help.stdout, "wip "+cmd+" "+position) || len(help.calls) != 0 {
			t.Errorf("help %+v", help)
		}
		checkUsageError(t, cmd, "--help=false", "--session-id", id)
		checkUsageError(t, cmd, "1", "2", "--session-id", id)
		checkUsageError(t, cmd, "1", "--session-id", "bad")
		checkUsageError(t, cmd, "1", "--session-id", id, "--session-id", id)
		checkUsageError(t, cmd, "1")
	}
	checkUsageError(t, "step-finish", "1", "--session-id", id)
	for _, value := range []string{"", "0", "-1", "+1", "1.0", "1e3", "0x1", "1_0", " 1", "9223372036854775808"} {
		checkUsageError(t, "step-start", "x", "--session-id", id, "--task-id="+value)
		checkUsageError(t, "step-finish", "--session-id", id, "--outcome=succeeded", "--", value)
	}
	for _, name := range []string{"", " \t ", "\u2003", "\xff", "  \x00x", "-", "-test.verbose"} {
		checkUsageError(t, "step-start", name, "--session-id", id)
	}
	for _, value := range []string{"", "failed ", "success", "canceled", "FAILED", "interrupted\x1b"} {
		checkUsageError(t, "step-finish", "1", "--session-id", id, "--outcome="+value)
	}
	checkUsageError(t, "step-start", "x", "--session-id", id, "--task-id=3", "--task-id=4")
	checkUsageError(t, "step-finish", "1", "--session-id", id, "--outcome=failed", "--outcome=succeeded")
	task := int64(9223372036854775807)
	got := invoke("step-start", "--session-id", id, "--task-id=9223372036854775807", "--", "-test.verbose")
	if got.code != 0 || len(got.calls) != 1 || got.calls[0].Name != "-test.verbose" || got.calls[0].TaskID == nil || *got.calls[0].TaskID != task {
		t.Errorf("task %+v", got)
	}
	checkCall(t, cli.Operation{Command: "step-finish", Method: "step.finish", SessionID: id, StepID: task, Outcome: "failed"}, "step-finish", "9223372036854775807", "--session-id", id, "--outcome", "failed")
	for _, flag := range []string{"--\x1b[2J", "--session-id=\x1b[2J", "--task-id=\xff", "--bad\nnext", "--bad\u202e"} {
		bad := invoke("step-start", "x", flag, "--json")
		if bad.code != 2 || bad.stdout != "" || strings.ContainsAny(bad.stderr, "\x1b\xff\u202e") || strings.Contains(bad.stderr, "\nnext") {
			t.Errorf("unsafe diagnostic %q", bad.stderr)
		}
	}
}

func TestStepHelpAndFlagNames(t *testing.T) {
	const id = "51a935b3-1f24-4832-92e4-712ce2504917"
	for _, cmd := range []string{"step-start", "step-finish"} {
		if canonical, alternate := invoke(cmd, "--help"), invoke("help", cmd); alternate.code != 0 || canonical.stdout != alternate.stdout || alternate.stderr != "" || len(alternate.calls) != 0 {
			t.Errorf("%s help: %+v", cmd, alternate)
		}
	}
	for _, name := range []string{"task-id", "session-id"} {
		checkCall(t, cli.Operation{Command: "step-start", Method: "step.start", SessionID: id, Name: name}, "step-start", name, "--session-id", id)
		for _, suffix := range [][]string{{}, {"--help"}} {
			checkUsageError(t, append([]string{"step-start", name, "--session-id=" + id, "--session-id=" + id}, suffix...)...)
			checkUsageError(t, append([]string{"step-start", name, "-test.verbose", "--session-id=" + id}, suffix...)...)
		}
	}
}

func TestPlanValidateHelp(t *testing.T) {
	got := invoke("plan-validate", "--help")
	for _, line := range []string{"wip plan-validate <file>", "wip plan-validate --session-id", "--session-id", "--json", "ready", "unresolved", "exit 0", "exit 1"} {
		if !strings.Contains(got.stdout, line) {
			t.Fatalf("missing %q in %s", line, got.stdout)
		}
	}
}

func TestPlanUsage(t *testing.T) {
	const id = "51a935b3-1f24-4832-92e4-712ce2504917"
	for _, cmd := range []string{"plan-approve", "plan-reject", "task-start", "task-done"} {
		args := []string{cmd, "--session-id", id}
		if cmd == "task-start" || cmd == "task-done" {
			checkUsageError(t, args...)
			args = append(args, "3")
		} else {
			checkUsageError(t, args...)
			args = append(args, "--revision", "1")
			if cmd == "plan-reject" {
				checkUsageError(t, args...)
				checkUsageError(t, append(args, "--reason", "--json")...)
				for _, reason := range []string{"", "  \t\r\n", "\xff", "\x1b", "\x00", "\r", "\u202e"} {
					checkUsageError(t, append(args, "--reason", reason)...)
				}
				args = append(args, "--reason", "  Уточнить\r\n\tmore  ")
			} else {
				checkUsageError(t, append(args, "--reason", "x")...)
			}
		}
		invalidSession := slices.Clone(args)
		invalidSession[2] = "wrong"
		checkUsageError(t, invalidSession...)
		checkUsageError(t, append(args, "extra")...)
		checkUsageError(t, append(args, "--session-id", id)...)
		checkUsageError(t, append(args, "--json", "--json")...)
		checkUsageError(t, append(args, "--actor", "one", "--actor", "two")...)
		checkUsageError(t, append(args, "--actor", "--json")...)
		for _, actor := range []string{"", "  ", "\xff", "\x1b", "\n", "\t", "\u202e"} {
			checkUsageError(t, append(args, "--actor", actor)...)
		}
		for _, value := range []string{"0", "-1", "1.5", "+1", "9223372036854775808", ""} {
			if cmd == "task-start" || cmd == "task-done" {
				checkUsageError(t, cmd, "--session-id", id, value)
			} else {
				invalidRevision := slices.Clone(args)
				invalidRevision[4] = value
				checkUsageError(t, invalidRevision...)
			}
		}
	}
	max := int64(9223372036854775807)
	checkOperation := func(want cli.Operation, args ...string) {
		t.Helper()
		got := invoke(args...)
		if got.code != 0 || len(got.calls) != 1 || !reflect.DeepEqual(got.calls[0], want) {
			t.Fatalf("%q: %+v", args, got)
		}
	}
	checkOperation(cli.Operation{Command: "plan-reject", Method: "plan.reject", SessionID: id, Revision: &max, Actor: " worker ", Reason: "  Уточнить\r\n\tmore  ", JSON: true}, "plan-reject", "--session-id", id, "--revision", "9223372036854775807", "--actor", " worker ", "--reason", "  Уточнить\r\n\tmore  ", "--json")
	checkOperation(cli.Operation{Command: "task-start", Method: "task.start", SessionID: id, TaskID: &max}, "task-start", "9223372036854775807", "--session-id", id)
	for _, cmd := range []string{"plan-import", "plan-validate", "plan-preview", "plan-export", "plan-show"} {
		args := []string{cmd, "--session-id", id}
		if cmd == "plan-import" || cmd == "plan-validate" {
			args = append(args, "plan.md")
			if cmd == "plan-import" {
				checkUsageError(t, cmd, "--session-id", id)
			} else {
				checkOperation(cli.Operation{Command: cmd, Method: "plan.validate", SessionID: id}, cmd, "--session-id", id)
				checkUsageError(t, cmd, "--session-id", id, " ")
			}
		}
		checkUsageError(t, cmd)
		checkUsageError(t, append(args, "--session-id", id)...)
		checkUsageError(t, append(args, "--json", "--json")...)
		checkUsageError(t, append(args, "extra")...)
		if cmd != "plan-import" && cmd != "plan-validate" {
			for _, value := range []string{"0", "-1", "1.5", "+1", "9223372036854775808", ""} {
				checkUsageError(t, append(args, "--revision="+value)...)
			}
			checkUsageError(t, append(args, "--revision=1", "--revision=2")...)
		}
	}
}

func TestQueryUsage(t *testing.T) {
	const id = "51a935b3-1f24-4832-92e4-712ce2504917"
	for _, name := range []string{"session-next", "session-status", "task-list", "task-show"} {
		args := []string{name}
		if name == "task-show" {
			args = append(args, "3")
		}
		checkUsageError(t, args...)
		checkUsageError(t, append(args, "--session-id", id, "--session-id", id)...)
		checkUsageError(t, append(args, "--session-id", id, "--json", "--json")...)
		checkUsageError(t, append(args, "--session-id", id, "--task-id", "3")...)
	}
	for _, idText := range []string{"0", "-1", "+1", "1.2", "9223372036854775808"} {
		checkUsageError(t, "task-show", idText, "--session-id", id)
	}
	max := int64(9223372036854775807)
	got := invoke("task-show", "9223372036854775807", "--session-id", id)
	if got.code != 0 || len(got.calls) != 1 || !reflect.DeepEqual(got.calls[0], cli.Operation{Command: "task-show", Method: "task.show", SessionID: id, TaskID: &max}) {
		t.Fatal(got)
	}
}

func TestPasswordUsage(t *testing.T) {
	for _, flags := range [][]string{{"-hh=false"}, {"--help", "-hh=false"}, {"-hh"}, {"-h", "-hh=true"}, {"--help", "-h=false"}} {
		got := invoke(append([]string{"password-clear"}, flags...)...)
		if got.code != 2 || got.stdout != "" || got.stderr == "" || len(got.calls) != 0 {
			t.Errorf("accepted repeated help for %q", flags)
		}
	}
	for _, name := range []string{"password-status", "password-clear"} {
		checkCall(t, cli.Operation{Command: name, JSON: true}, name, "--json")
		for _, flag := range []string{"private-input", "--stdin", "--password=private-input"} {
			got := invoke(name, flag)
			if got.code != 2 || got.stdout != "" || got.stderr == "" || len(got.calls) != 0 || strings.Contains(got.stderr, "private-input") {
				t.Error("wrong usage response")
			}
		}
	}
	checkCall(t, cli.Operation{Command: "password-set", Stdin: true, JSON: true}, "password-set", "--stdin", "--json")
	for _, args := range [][]string{
		{"password-set", "private-input"},
		{"password-set", "--stdin", "private-input"},
		{"password-set", "--", "private-input"},
		{"password-set", "--password=private-input"},
		{"password-set", "--stdin=private-input"},
		{"password-set", "--json", "--json"},
		{"password-set", "--stdin", "--stdin"},
		{"password-set", "--help", "private-input"},
		{"password-set", "--help", "--private-input"},
		{"password-set", "--help", "-h"},
		{"password-set", "--help", "-test.private-input"},
		{"--private-input", "password-set"},
		{"private-input", "password-set"},
		{"help", "password-set", "private-input"},
	} {
		got := invoke(args...)
		if got.code != 2 || got.stdout != "" || got.stderr == "" || len(got.calls) != 0 || strings.Contains(got.stderr, "private-input") {
			t.Errorf("unsafe usage response for %q", args)
		}
	}
}

func TestPlanWaitFlags(t *testing.T) {
	const session = "f0d7b154-18fe-4331-bbab-03787da029be"
	checkUsageError(t, "plan-wait", "--session-id", session)
	checkUsageError(t, "plan-wait", "--revision", "1")
	checkUsageError(t, "plan-wait", "--session-id", session, "--revision", "0")
	checkUsageError(t, "plan-wait", "--session-id", session, "--revision", "1", "--actor", "owner")
}

func TestSessionContextFlags(t *testing.T) {
	id := "51a935b3-1f24-4832-92e4-712ce2504918"
	for _, args := range [][]string{{}, {"--session-id", "bad"}, {"--session-id", id, "--task-id", "0"}, {"--session-id", id, "--task-id", "1.5"}, {"--session-id", id, "extra"}} {
		got := invoke(append([]string{"session-context"}, args...)...)
		if got.code != 2 || len(got.calls) != 0 || got.stdout != "" {
			t.Fatal(got)
		}
	}
	for _, args := range [][]string{{"--view", ""}, {"--view", "unknown"}, {"--view", "task", "--view", "review"}, {"--view", "task", "--task-id", "-1"}} {
		checkUsageError(t, append([]string{"session-context", "--session-id", id}, args...)...)
	}
	if help := invoke("session-context", "--help").stdout; !strings.Contains(help, "--task-id") || !strings.Contains(help, "--session-id") {
		t.Fatal(help)
	}
}

func TestQuestionHelp(t *testing.T) {
	for cmd, phrases := range map[string][]string{
		"plan-wait":     {"--answers", "answered", "approval"},
		"plan-validate": {"questions", "--stdin"},
		"plan-import":   {"Question", "--stdin"},
	} {
		got := invoke(cmd, "--help")
		for _, phrase := range phrases {
			if !strings.Contains(got.stdout, phrase) || got.code != 0 || len(got.calls) != 0 {
				t.Fatalf("missing %q in %s", phrase, got.stdout)
			}
		}
	}
}

func TestTestingRoundHelp(t *testing.T) {
	for cmd, phrases := range map[string][]string{
		"task-add":        {"--testing-task", "--review-id", "repeat final testing"},
		"step-start":      {"--testing-task", "--actor tdd", "retry"},
		"session-verify":  {"testing_step_id", "source_revision", "source_digest"},
		"session-context": {"testing_task", "--view verify"},
		"step-finish":     {"failed", "interrupted", "succeeded"},
	} {
		got := invoke(cmd, "--help")
		for _, phrase := range phrases {
			if got.code != 0 || len(got.calls) != 0 || !strings.Contains(strings.ToLower(got.stdout), phrase) {
				t.Fatalf("%s --help missing %q in %s", cmd, phrase, got.stdout)
			}
		}
	}
}
