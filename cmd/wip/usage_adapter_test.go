package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUsageAdapter(t *testing.T) {
	adapter := os.Getenv("WIP_USAGE_ADAPTER")
	if adapter == "" {
		t.Skip("Set WIP_USAGE_ADAPTER to the isolated companion script for integration")
	}
	if !filepath.IsAbs(adapter) {
		t.Fatal("Expected an absolute adapter path")
	}
	c := newEditor(t, "# Goal\n## Task 1 Work")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("step-start", "work", "--task-id", "1")
	const fixture = `{"type":"session_meta","payload":{"id":"worker-a","secret":"PRIVATE"}}
{"type":"event_msg","payload":{"type":"task_started","prompt":"PRIVATE"}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":100,"cached_input_tokens":60,"output_tokens":10,"total_tokens":110},"total_token_usage":{"input_tokens":100,"cached_input_tokens":60,"output_tokens":10,"total_tokens":110}}}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":100,"cached_input_tokens":60,"output_tokens":10,"total_tokens":110},"total_token_usage":{"input_tokens":100,"cached_input_tokens":60,"output_tokens":10,"total_tokens":110}}}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":80,"cached_input_tokens":20,"output_tokens":5,"total_tokens":85},"total_token_usage":{"input_tokens":180,"cached_input_tokens":80,"output_tokens":15,"total_tokens":195}}}}
{"type":"event_msg","payload":{"type":"token_count_reset","previous_total_tokens":195}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":20,"cached_input_tokens":5,"output_tokens":2,"total_tokens":22},"total_token_usage":{"input_tokens":20,"cached_input_tokens":5,"output_tokens":2,"total_tokens":22}}}}
{"type":"event_msg","payload":{"type":"task_complete","reasoning":"PRIVATE"}}
`
	source := filepath.Join(t.TempDir(), "PRIVATE.jsonl")
	if err := os.WriteFile(source, []byte(fixture), 0600); err != nil {
		t.Fatal(err)
	}
	server := c.cmd("server-state")
	submit := func(actor string, success bool) {
		t.Helper()
		cmd := exec.Command(adapter, "--session-id", c.id, "--revision", "1", "--worker-id", "worker-a", "--actor", actor, "--task-id", "1", "--step-id", "1", "--stage", "implementation", "--observed-at", "2026-01-02T10:00:00Z", "--source", source, "--submit", server.Path)
		cmd.Env = append(server.Env, "PATH=/usr/bin:/bin")
		got, err := cmd.CombinedOutput()
		if (err == nil) != success || strings.Contains(string(got), "PRIVATE") {
			t.Fatal(err, string(got))
		}
	}
	before := c.run("session-export", "--json")
	submit("tdd", true)
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	submit("tdd", true)
	submit("other", false)
	s := c.usageSummary()
	if s == nil || s.Totals.Requests != 3 || s.Totals.Input != 200 || s.Totals.Output != 17 || *s.Totals.Cached != 85 || *s.Totals.Uncached != 115 {
		t.Fatal(s)
	}
	if c.run("session-export", "--json") != before {
		t.Fatal("usage changed session export")
	}
	url := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc") + "/dashboard/session/" + c.id
	for _, text := range []string{before, c.run("usage-list", "--json"), c.run("usage-summary", "--json"), c.run("session-history", "--commands", "--json"), dashboardPage(t, url, 200, c.id), dashboardPage(t, url+"/activity?view=commands", 200, "usage-add")} {
		if strings.Contains(text, "PRIVATE") {
			t.Fatal("private source content exposed")
		}
	}
}
