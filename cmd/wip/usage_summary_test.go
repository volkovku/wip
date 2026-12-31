package main_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func (c editorCLI) usageSummary() *rpc.UsageSummary {
	c.t.Helper()
	raw := c.run("usage-summary", "--json")
	var result rpc.UsageResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil || result.SessionID != c.id {
		c.t.Fatal(err, raw)
	}
	return result.Usage
}

func (c editorCLI) usagePage(args ...string) rpc.UsagePage {
	c.t.Helper()
	raw := c.run(append([]string{"usage-list", "--json"}, args...)...)
	var page rpc.UsagePage
	if err := json.Unmarshal([]byte(raw), &page); err != nil || page.SessionID != c.id {
		c.t.Fatal(err, raw)
	}
	return page
}

func TestUsageSummary(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 6 Work")
	defer output(t, c.cmd("server-stop"))
	if c.usageSummary() != nil || c.usagePage().Totals != nil || !strings.Contains(c.run("usage-summary"), "unknown") {
		t.Fatal("missing usage")
	}
	c.run("plan-approve", "--revision", "1")
	c.run("step-start", "work", "--task-id", "6")
	c.run("usage-add", usageSample)
	second := `{"actor":"review","worker_id":"worker-b","sample_id":"second","revision":1,"stage":"independent_review","observed_at":"2026-01-02T10:01:00Z","input_tokens":1000,"cached_input_tokens":900,"output_tokens":10}`
	c.run("usage-add", second)
	c.run("usage-add", second)
	before := c.run("session-history", "--json")
	raw := c.run("usage-summary", "--json")
	s := c.usageSummary()
	if s == nil || raw != c.run("usage-summary", "--json") || len(raw) > 16<<10 {
		t.Fatal(raw)
	}
	total := s.Totals
	if total.Requests != 2 || total.Input != 387008 || total.Output != 47 || total.Cached == nil || *total.Cached != 14084 || total.Uncached == nil || *total.Uncached != 372924 || total.KnownRequests != 2 || total.KnownInput != 387008 || total.Partial || total.Share == nil || fmt.Sprintf("%.2f", *total.Share*100) != "3.64" {
		t.Fatal(raw)
	}
	if s.Workers != 2 || s.Peak == nil || s.Peak.Input != 386008 || len(s.TopUncached) != 2 || s.TopUncached[0].SampleID != "request-42" || *s.TopUncached[0].Uncached != 372824 {
		t.Fatal(raw)
	}
	for dimension, rows := range map[string][]rpc.UsageGroup{"actor": s.Actors.Rows, "worker": s.ByWorker.Rows, "task": s.Tasks.Rows, "stage": s.Stages.Rows} {
		if len(rows) != 2 || rows[0].Input != 386008 || rows[1].Input != 1000 {
			t.Fatal(dimension, rows)
		}
	}
	if s.Tasks.Rows[1].Name != "session" || s.Stages.Rows[0].Name != "unclassified" || s.Stages.Rows[1].Name != "independent_review" {
		t.Fatal(raw)
	}
	text := c.run("usage-summary")
	if !strings.Contains(text, "Largest uncached requests\n") {
		t.Fatal(text)
	}
	for _, want := range []string{"Reported usage", "2 requests", "Input 387008", "Output 47", "Cached 14084", "Uncached 372924", "Cache share 3.64%", "2 of 2 requests", "worker-a / request-42", "372824", "386008", "independent_review"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
	if after := c.run("session-history", "--json"); after != before {
		t.Fatal(after)
	}
	c.run("usage-add", strings.NewReplacer("worker-b", "worker-c", "second", "third", "1000", "700", `"cached_input_tokens":900,`, "").Replace(second))
	c.run("usage-add", `{"actor":"tdd","worker_id":"worker-d","sample_id":"gap","revision":1,"observed_at":"2026-01-02T10:00:00Z","reason":"excluded_worker"}`)
	s = c.usageSummary()
	if s.Workers != 3 || s.Totals.Requests != 3 || s.Totals.Gaps != 1 || s.Totals.Input != 387708 || s.Totals.KnownRequests != 2 || s.Totals.KnownInput != 387008 || *s.Totals.Uncached != 372924 || !s.Totals.Partial || s.Gaps[0].Reason != "excluded_worker" || s.Excluded.Rows[0].Name != "worker-d" {
		t.Fatal(s)
	}
	text = c.run("usage-summary")
	if !strings.Contains(text, "Largest uncached requests · partial\n") {
		t.Fatal(text)
	}
	for _, want := range []string{"partial", "2 of 3 requests", "387008 of 387708 input", "excluded_worker", "worker-d"} {
		if !strings.Contains(text, want) {
			t.Fatal(want, text)
		}
	}
}

func TestUsageCoverage(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 Work")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	const base = `{"actor":"tdd","worker_id":"worker-a","sample_id":"first","revision":1,"observed_at":"2026-01-02T10:00:00Z",`
	c.run("usage-add", base+`"reason":"unavailable"}`)
	s := c.usageSummary()
	if s == nil || s.Totals.Requests != 0 || s.Totals.Gaps != 1 || s.Peak != nil || s.Totals.Cached != nil || !strings.Contains(c.run("usage-summary"), "unknown") {
		t.Fatal(s)
	}
	c.run("usage-add", strings.Replace(base, "first", "next", 1)+`"input_tokens":10,"output_tokens":0}`)
	s = c.usageSummary()
	if s.Totals.Share != nil || s.Totals.Cached != nil || s.Totals.Uncached != nil || !s.Totals.Partial {
		t.Fatal(s)
	}
	c.run("usage-add", strings.Replace(base, "first", "zero", 1)+`"input_tokens":0,"cached_input_tokens":0,"output_tokens":0}`)
	s = c.usageSummary()
	if s.Totals.Share != nil || s.Totals.Cached == nil || *s.Totals.Cached != 0 || *s.Totals.Uncached != 0 || s.Totals.KnownRequests != 1 {
		t.Fatal(s)
	}
	c.run("usage-add", strings.Replace(base, "first", "none", 1)+`"input_tokens":10,"cached_input_tokens":0,"output_tokens":0}`)
	s = c.usageSummary()
	if s.Totals.Share == nil || *s.Totals.Share != 0 || !strings.Contains(c.run("usage-summary"), "0.00%") {
		t.Fatal(s)
	}
}

func TestUsagePages(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 Work")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	for i := 24; i >= 0; i-- {
		c.run("usage-add", fmt.Sprintf(`{"actor":"tdd","worker_id":"worker-%02d","sample_id":"same","revision":1,"observed_at":"2026-01-02T10:00:00Z","input_tokens":1000000000,"cached_input_tokens":0,"output_tokens":1000000000}`, i))
	}
	s := c.usageSummary()
	if s.Workers != 25 || s.Totals.Input != 25_000_000_000 || s.Totals.Output != 25_000_000_000 || len(s.ByWorker.Rows) != 20 || s.ByWorker.Omitted != 5 || s.ByWorker.Rows[0].Name != "worker-00" || len(s.TopUncached) != 5 || s.TopUncached[4].WorkerID != "worker-04" {
		t.Fatal(s)
	}
	first := c.usagePage()
	if first.Limit != 20 || len(first.Samples) != 20 || first.Omitted != 5 || first.Samples[0].WorkerID != "worker-24" {
		t.Fatal(first)
	}
	next := c.usagePage("--offset", "20", "--limit", "100")
	if next.Omitted != 0 || len(next.Samples) != 5 || next.Samples[4].WorkerID != "worker-00" || next.Totals.Input != 25_000_000_000 {
		t.Fatal(next)
	}
	groups := c.usagePage("--group", "worker", "--offset", "20", "--limit", "2")
	if groups.Omitted != 3 || len(groups.Groups) != 2 || groups.Groups[0].Name != "worker-20" || groups.Totals.Input != 25_000_000_000 {
		t.Fatal(groups)
	}
	lookup := []string{"--worker-id", "worker-15", "--sample-id", "same"}
	exact := c.usagePage(lookup...)
	if len(exact.Samples) != 1 || exact.Samples[0].WorkerID != "worker-15" || exact.Totals.Input != 25_000_000_000 {
		t.Fatal(exact)
	}
	if text := c.run(append([]string{"usage-list"}, lookup...)...); !strings.Contains(text, "worker-15 / same") || !strings.Contains(text, "25000000000") {
		t.Fatal(text)
	}
	for _, args := range [][]string{{"--offset", "-1"}, {"--limit", "0"}, {"--limit", "101"}, {"--group", "x"}, {"--worker-id", "worker-15"}, {"--sample-id", "same"}, {"--group", "task", "--worker-id", "worker-15", "--sample-id", "same"}} {
		cmd := c.cmd(append([]string{"usage-list", "--session-id", c.id}, args...)...)
		if out, err := cmd.Output(); err == nil || len(out) != 0 {
			t.Fatal(args, err, string(out))
		}
	}
	c.reject("not found", "usage-list", "--worker-id", "worker-99", "--sample-id", "same")
	other := strings.TrimSpace(output(t, c.cmd("session-start", "--project-id", "reader", "--issue", "Other", "--branch", "demo", "--working-tree", "/missing")))
	another := editorCLI{t, c.cmd, other}
	if another.usageSummary() != nil {
		t.Fatal("cross-session usage")
	}
	another.reject("not found", append([]string{"usage-list"}, lookup...)...)
}
