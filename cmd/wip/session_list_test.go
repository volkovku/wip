package main_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSessionDiscovery(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	for _, name := range []string{"project-list", "session-list"} {
		if got := run(name, "--json"); got != "[]\n" {
			t.Fatal(got)
		}
	}
	var requests atomic.Int64
	trap := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer trap.Close()
	start := func(project, branch, issue string) string {
		return strings.TrimSpace(run("session-start", "--project-id", project, "--issue", issue, "--branch", branch, "--working-tree", "/missing"))
	}
	first := start("a", "main", trap.URL)
	other := start("A", "main", "other")
	last := start("a", "dev", "goal\nprivate")
	history := run("session-history", "--session-id", first, "--json")
	projects := "A\t1\na\t2\n"
	sessions := fmt.Sprintf("%s\tA\topen\tother\n%s\ta\topen\tgoal\n%s\ta\topen\t%s\n", other, last, first, trap.URL)
	jsonSessions := fmt.Sprintf(`[{"session_id":"%s","project_id":"A","state":"open","issue":"other"},{"session_id":"%s","project_id":"a","state":"open","issue":"goal"},{"session_id":"%s","project_id":"a","state":"open","issue":"%s"}]`+"\n", other, last, first, trap.URL)
	for range 2 {
		if got := run("project-list"); got != projects {
			t.Fatal(got)
		}
		if got := run("project-list", "--json"); got != `[{"project_id":"A","sessions":1},{"project_id":"a","sessions":2}]`+"\n" {
			t.Fatal(got)
		}
		if got := run("session-list"); got != sessions {
			t.Fatal(got)
		}
		if got := run("session-list", "--json"); got != jsonSessions {
			t.Fatal(got)
		}
		if got := run("session-list", "--project-id", "a"); got != strings.SplitN(sessions, "\n", 2)[1] {
			t.Fatal(got)
		}
		if got := run("session-list", "--project-id", "a ", "--json"); got != "[]\n" {
			t.Fatal(got)
		}
	}
	if run("session-history", "--session-id", first, "--json") != history || requests.Load() != 0 {
		t.Fatal("listing changed history or contacted issue")
	}
	if got := run("session-history", "--session-id", first, "--commands", "--json"); strings.Contains(got, "-list") {
		t.Fatal(got)
	}
	run("server-stop")
}
