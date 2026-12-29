package main_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

func approveDashboard(t *testing.T, target, origin, tag string, want int) {
	t.Helper()
	r, err := http.NewRequest(http.MethodPost, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if tag != "" {
		r.Header.Set("X-Wip-Approve", tag)
	}
	client := http.Client{Timeout: 5 * time.Second}
	response, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != want {
		t.Fatalf("approve %s: got %d want %d", target, response.StatusCode, want)
	}
}

func approvalTag(t *testing.T, plan, id, revision string) string {
	t.Helper()
	page := dashboardPage(t, plan+"?revision="+revision, 200, id, "Revision "+revision, "Approve plan")
	tag := regexp.MustCompile(`data-approval="([a-f0-9]+)"`).FindStringSubmatch(page)
	if tag == nil {
		t.Fatal("missing approval binding")
	}
	return tag[1]
}

func TestDashboardApproval(t *testing.T) {
	c := newEditor(t, "# Stored original\n## Task 1 First\n")
	origin := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc")
	plan := origin + "/dashboard/session/" + c.id + "/plan"
	tag := approvalTag(t, plan, c.id, "1")
	post := plan + "/approve?revision=1"
	dashboardPage(t, post, 405)
	approveDashboard(t, post, "", tag, 403)
	approveDashboard(t, post, "https://outside.invalid", tag, 403)
	approveDashboard(t, post, origin, "", 403)
	approveDashboard(t, plan+"/approve", origin, tag, 400)
	approveDashboard(t, post, origin, "another-session", 409)
	c.expectNext("approve")
	if strings.Contains(c.run("plan-preview"), "Approve plan") {
		t.Fatal("offline preview exposed dashboard action")
	}
	approveDashboard(t, post, origin, tag, 204)
	approveDashboard(t, post, origin, tag, 409)
	c.expectNext("start")
	if history := c.run("session-history", "--json"); strings.Count(history, `"kind":"plan-approved"`) != 1 || !strings.Contains(history, "dashboard") {
		t.Fatal(history)
	}
	if got := dashboardPage(t, plan+"?revision=1", 200, "Approval approved"); strings.Contains(got, "Approve plan") {
		t.Fatal("approval still active")
	}
	c.run("plan-edit", "--goal", "Draft")
	stale := approvalTag(t, plan, c.id, "2")
	c.run("plan-edit", "--goal", "Newer draft")
	approveDashboard(t, plan+"/approve?revision=2", origin, stale, 409)
	if got := dashboardPage(t, plan+"?revision=2", 200); strings.Contains(got, "Approve plan") {
		t.Fatal("offered superseded draft")
	}
	rejected := approvalTag(t, plan, c.id, "3")
	c.run("plan-reject", "--revision", "3", "--reason", "Clarify")
	approveDashboard(t, plan+"/approve?revision=3", origin, rejected, 409)
	c.run("plan-edit", "--goal", "Corrected")
	approveDashboard(t, plan+"/approve?revision=4", origin, approvalTag(t, plan, c.id, "4"), 204)
	if got := c.run("plan-show"); !strings.Contains(got, "Corrected") || !strings.Contains(got, "approved") {
		t.Fatal(got)
	}
}

func TestDashboardProjectsApproval(t *testing.T) {
	c := newEditor(t, "# Original\n## Task 1 First\n")
	defer output(t, c.cmd("server-stop"))
	origin := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc")
	plan := origin + "/dashboard/session/" + c.id + "/plan"
	index := origin + "/dashboard/"
	row := func(revision string) string {
		t.Helper()
		body := dashboardPage(t, index, 200, `id="select-`+c.id+`"`, `id="approve-selected"`, `id="delete-selected"`, "0 selected")
		match := regexp.MustCompile(`id="approve-` + c.id + `"[^>]*data-revision="` + revision + `" data-approval="([a-f0-9]+)"`).FindStringSubmatch(body)
		if match == nil || match[1] != approvalTag(t, plan, c.id, revision) {
			t.Fatalf("missing approval for displayed revision %s", revision)
		}
		return match[1]
	}
	tag := row("1")
	approveDashboard(t, plan+"/approve?revision=1", origin, tag, 204)
	dashboardPage(t, index, 200, `id="approve-`+c.id+`" disabled`)
	c.run("plan-draft")
	stale := row("2")
	c.run("plan-edit", "--goal", "Newer")
	approveDashboard(t, plan+"/approve?revision=2", origin, stale, 409)
	c.run("session-pause", "--reason", "Hold")
	approveDashboard(t, plan+"/approve?revision=3", origin, row("3"), 204)
	dashboardPage(t, index, 200, "Paused", `id="approve-`+c.id+`" disabled`)
	if got := c.run("session-history", "--json"); strings.Count(got, `"kind":"plan-approved"`) != 2 || strings.Count(got, `"actor":"dashboard"`) != 2 {
		t.Fatal(got)
	}
}
