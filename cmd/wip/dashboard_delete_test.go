package main_test

import (
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func deletionToken(t *testing.T, page string) string {
	t.Helper()
	match := regexp.MustCompile(`name="confirmation" value="([^"]+)"`).FindStringSubmatch(page)
	if match == nil {
		t.Fatal("no session-specific deletion confirmation")
	}
	return match[1]
}

func postDeletion(t *testing.T, target, origin, token string, want int) string {
	t.Helper()
	values := url.Values{"confirmation": {token}}
	req, err := http.NewRequest("POST", target, strings.NewReader(values.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != want || want == 303 && res.Header.Get("Location") != "/dashboard/" {
		t.Fatalf("delete: %d %q %v", res.StatusCode, data, err)
	}
	return string(data)
}

func TestDashboardDeleteSession(t *testing.T) {
	cmd, db := sessionServer(t)
	run := func(args ...string) string { return strings.TrimSpace(output(t, cmd(args...))) }
	origin := strings.TrimSuffix(run("server-start"), "/rpc")
	start := func() string {
		return run("session-start", "--project-id", "reader", "--issue", "Duplicate <issue>", "--branch", "main", "--working-tree", "/missing")
	}
	first, second := start(), start()
	page := origin + "/dashboard/session/" + first
	target := page + "/delete"
	indexPage := dashboardPage(t, origin+"/dashboard/", 200, first, second)
	for _, id := range []string{first, second} {
		link := `href="/dashboard/session/` + id + `/delete">Delete session</a>`
		if strings.Count(indexPage, link) != 1 {
			t.Fatalf("missing or duplicate index action for %s", id)
		}
	}
	dashboardPage(t, page, 200, "Delete session", "/dashboard/session/"+first+"/delete")
	dialog := dashboardPage(t, target, 200, first, "reader", "Duplicate &lt;issue&gt;", "open", "Cancel", "Delete permanently", "command log")
	if !strings.Contains(dialog, `href="/dashboard/tabler.min.css"`) || !strings.Contains(dialog, "container-fluid") || !strings.Contains(dialog, "btn-danger") {
		t.Fatal("missing fluid Tabler confirmation")
	}
	token := deletionToken(t, dialog)
	// Returning via Cancel and reloading the confirmation leave both sessions untouched.
	dashboardPage(t, page, 200)
	dashboardPage(t, target, 200)
	postDeletion(t, target, "", token, 403)
	postDeletion(t, target, "https://outside.invalid", token, 403)
	postDeletion(t, target, origin, "", 400)
	postDeletion(t, origin+"/dashboard/session/"+second+"/delete", origin, token, 409)
	checkSessionCounts(t, db, 1, 2)
	c := editorCLI{t, cmd, first}
	c.run("task-add", "--summary", "First")
	c.run("plan-approve", "--revision", "1")
	c.run("task-start", "1", "--actor", "Ada")
	c.run("plan-draft")
	c.run("session-pause", "--reason", "Hold")
	conflict := postDeletion(t, target, origin, token, 409)
	if !strings.Contains(conflict, "paused") || !strings.Contains(conflict, first) {
		t.Fatalf("stale confirmation: %s", conflict)
	}
	index := dashboardStream(t, origin+"/dashboard/events")
	live := dashboardStream(t, origin+"/dashboard/events?session="+first)
	<-index
	<-live
	token = deletionToken(t, conflict)
	postDeletion(t, target, origin, token, 303)
	for _, stream := range []chan string{index, live} {
		select {
		case msg := <-stream:
			if msg != "data: refresh" {
				t.Fatal(msg)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("missing delete refresh")
		}
	}
	postDeletion(t, target, origin, token, 404)
	dashboardPage(t, page, 404, "/dashboard/")
	dashboardPage(t, page+"/plan?revision=1", 404, "no longer exists", "/dashboard/")
	dashboardPage(t, target, 404)
	if got := dashboardPage(t, origin+"/dashboard/", 200, second); strings.Contains(got, first) {
		t.Fatal("deleted session listed")
	}
	checkSessionCounts(t, db, 1, 1)
	run("server-stop")
	origin = strings.TrimSuffix(run("server-start"), "/rpc")
	if got := run("project-list"); got != "reader\t1" {
		t.Fatal(got)
	}
	if got := run("session-list"); !strings.Contains(got, second) || strings.Contains(got, first) {
		t.Fatal(got)
	}
	target = origin + "/dashboard/session/" + second + "/delete"
	postDeletion(t, target, origin, deletionToken(t, dashboardPage(t, target, 200)), 303)
	if got := run("project-list", "--json"); got != "[]" {
		t.Fatal(got)
	}
	if got := run("session-list", "--json"); got != "[]" {
		t.Fatal(got)
	}

	id := start()
	c = editorCLI{t, cmd, id}
	c.run("plan-edit", "--goal", "Finished")
	c.run("plan-approve", "--revision", "1")
	c.run("session-review", `{"reporter":"Lin","revision":1,"decision":"approved","findings":[],"source_revision":"base","source_digest":"A"}`)
	c.run("session-finish")
	target = origin + "/dashboard/session/" + id + "/delete"
	postDeletion(t, target, origin, deletionToken(t, dashboardPage(t, target, 200, "finished")), 303)
	checkSessionCounts(t, db, 0, 0)
}
