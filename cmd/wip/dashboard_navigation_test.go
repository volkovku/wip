package main_test

import (
	"regexp"
	"strings"
	"testing"
)

func TestDashboardPlanNavigation(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Stored original\n## Task 1 First\n")
	defer output(t, c.cmd("server-stop"))
	origin := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc")
	other := strings.TrimSpace(output(t, c.cmd("session-start", "--project-id", "editor",
		"--issue", "Stored original\nExtra details", "--branch", "other", "--working-tree", "/missing")))
	if other == c.id {
		t.Fatal("expected distinct sessions")
	}
	session := "/dashboard/session/" + c.id
	otherPath := "/dashboard/session/" + other
	dashboardPage(t, origin+otherPath, 200, "Stored original", `href="`+otherPath+`/activity">Activity`)
	dashboardPage(t, origin+otherPath+"/activity", 200, "Stored original", `href="`+otherPath+`">Session`)
	plan := origin + session + "/plan"
	tag := approvalTag(t, plan, c.id, "1")
	link := regexp.MustCompile(`<a href="([^"]+)">(Projects|Session)</a>`)
	check := func(revision, state string) {
		t.Helper()
		if preview := c.run("plan-preview", "--revision", "1"); link.MatchString(preview) || strings.Contains(preview, "/dashboard/") || !strings.Contains(preview, "<style>") {
			t.Fatal("offline preview exposed dashboard navigation")
		}
		timeline := dashboardPage(t, origin+session+"/activity", 200, "Timeline")
		commands := dashboardPage(t, origin+session+"/activity?view=commands", 200, "Commands")
		page := dashboardPage(t, plan+"?revision="+revision, 200, "Approval "+state, `href="/dashboard/tabler.min.css"`, "container-fluid", "Stored original", "Original", "Русский")
		links := link.FindAllStringSubmatch(page, -1)
		if len(links) != 2 || links[0][2] != "Projects" || links[1][2] != "Session" ||
			links[0][1] != "/dashboard/" || links[1][1] != session || strings.Index(page, links[1][0]) > strings.Index(page, `id="original"`) {
			t.Fatalf("revision %s: unexpected plan links %q", revision, links)
		}
		dashboardPage(t, origin+links[0][1], 200, "<h1>Projects</h1>", "editor (2)", c.id, other)
		dashboardPage(t, origin+links[1][1], 200, `data-session="`+c.id+`"`, "Stored original", "Issue goal", "demo", `href="`+session+`/activity">Activity`)
		if dashboardPage(t, origin+session+"/activity", 200) != timeline || dashboardPage(t, origin+session+"/activity?view=commands", 200) != commands {
			t.Fatal("navigation changed the timeline or command log")
		}
	}
	check("latest", "pending")
	approveDashboard(t, plan+"/approve?revision=1", origin, tag, 204)
	check("latest", "approved")
	check("1", "approved")
}
