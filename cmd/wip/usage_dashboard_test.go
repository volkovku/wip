package main_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/cli"
	"github.com/volkovku/wip/internal/rpc"
)

func TestUsageDashboard(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 6 Work")
	defer output(t, c.cmd("server-stop"))
	url := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc") + "/dashboard/session/" + c.id
	check := func(expected ...string) {
		t.Helper()
		page := dashboardPage(t, url, 200, append([]string{"Reported usage", "reported-usage"}, expected...)...)
		dashboardPage(t, url+"/stats", 200, append([]string{"Reported usage", "reported-usage"}, expected...)...)
		var stats struct {
			Usage *rpc.UsageSummary `json:"usage,omitempty"`
		}
		stats.Usage = c.usageSummary()
		encoded, err := json.Marshal(stats)
		if err != nil {
			t.Fatal(err)
		}
		if stats.Usage == nil && string(encoded) != "{}" {
			t.Fatal(string(encoded))
		}
		var restored struct {
			Usage *rpc.UsageSummary `json:"usage,omitempty"`
		}
		if err := json.Unmarshal(encoded, &restored); err != nil {
			t.Fatal(err)
		}
		text := cli.UsageText(restored.Usage)
		if text != c.run("usage-summary") {
			t.Fatal(text)
		}
		for _, part := range expected {
			if !strings.Contains(strings.ToLower(text), strings.ToLower(part)) {
				t.Fatal(part, text)
			}
		}
		if strings.Contains(page, "PRIVATE") {
			t.Fatal("private source content exposed")
		}
	}
	check("Unknown")
	c.run("plan-approve", "--revision", "1")
	c.run("step-start", "work", "--task-id", "6")
	c.run("usage-add", usageSample)
	c.run("usage-add", `{"actor":"review","worker_id":"worker-b","sample_id":"second","revision":1,"stage":"independent_review","observed_at":"2026-01-02T10:01:00Z","input_tokens":1000,"cached_input_tokens":900,"output_tokens":10}`)
	check("2 requests", "Input 387008", "Output 47", "Cached 14084", "Uncached 372924", "Cache share 3.64%", "2 of 2 requests", "worker-a / request-42", "386008", "372824", "worker-b", "independent_review")
	c.run("usage-add", `{"actor":"review","worker_id":"worker-c","sample_id":"third","revision":1,"observed_at":"2026-01-02T10:01:00Z","input_tokens":100,"output_tokens":1}`)
	c.run("usage-add", `{"actor":"review","worker_id":"worker-d","sample_id":"gap","revision":1,"observed_at":"2026-01-02T10:01:00Z","reason":"excluded_worker"}`)
	check("partial", "2 of 3 requests", "387008 of 387108 input", "excluded_worker", "worker-d")
	c.run("step-finish", "1", "--outcome", "succeeded")
	c.run("task-done", "6")
	c.run("session-review", bindSnapshot(approvalReport, "A"))
	c.run("session-finish")
	check("partial", "2 of 3 requests", "387008 of 387108 input", "excluded_worker", "worker-d")
}
