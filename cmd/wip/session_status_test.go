package main_test

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSessionStatusPersisted(t *testing.T) {
	cmd, db := sessionServer(t)
	const id = "51a935b3-1f24-4832-92e4-712ce2504917"
	first := strings.TrimSpace(output(t, cmd("session-start", "--project-id", "ader", "--issue", "Preserve link selection across resize", "--branch", "issue/link-navigation", "--working-tree", "/src/ader-links")))
	failure(t, cmd("session-status", "--session-id", id, "--json"), "session not found")
	checkSessionCounts(t, db, 1, 1)
	write, err := sql.Open("sqlite", cmd("server-state").Dir+"/data/wip/wip.db")
	if err != nil {
		t.Fatal(err)
	}
	defer write.Close()
	started := time.Date(2026, 12, 26, 12, 0, 0, 123456000, time.UTC)
	if _, err := write.Exec("UPDATE sessions SET started_at=?,last_activity_at=? WHERE session_id=?", started.UnixMicro(), started.UnixMicro(), first); err != nil {
		t.Fatal(err)
	}
	const goal = "Preserve link selection across resize"
	const stamp = "2026-12-26T12:00:00.123456Z"
	const text = goal + "\nState    open\nStage    import\nProgress 0/0 · 0 blocked\nReason   Import a plan\nProject  ader\nBranch   issue/link-navigation\nTree     /src/ader-links\nStarted  " + stamp + "\nActivity " + stamp + "\n"
	want := `{"last_activity_at":"` + stamp + `","session_id":"` + first + `","project_id":"ader","goal":"` + goal + `","state":"open","branch":"issue/link-navigation","working_tree":"/src/ader-links","started_at":"` + stamp + `","finished_at":null,"issue":{"kind":"prompt","value":"` + goal + `"},"workflow":{"revision":null,"approval":null,"stage":"import","completed":0,"total":0,"blocked":0,"reason":"Import a plan","latest_reports":[]}}` + "\n"
	for _, selector := range []string{first, strings.ToUpper(first), strings.ReplaceAll(first, "-", ""), "{" + first + "}", "urn:uuid:" + first} {
		if got := output(t, cmd("session-status", "--session-id", selector)); got != text {
			t.Errorf("%s text %q", selector, got)
		}
		if got := output(t, cmd("session-status", "--session-id", selector, "--json")); got != want {
			t.Errorf("%s JSON %q", selector, got)
		}
	}
	checkSessionCounts(t, db, 1, 1, 10)
	line := strings.Repeat("界", 120) + "尾"
	issue := " \r\n\t " + line + " \r\nsecond"
	if _, err := write.Exec("INSERT INTO sessions VALUES (?,?,?,?,?,?,?,?,?)", id, "ader", "file", issue, "feature\x1b[2J", "tree\nlabel", started.UnixMicro(), started.Add(time.Second).UnixMicro(), started.Add(time.Second).UnixMicro()); err != nil {
		t.Fatal(err)
	}
	got := output(t, cmd("session-status", "--session-id", id))
	if got != strings.Repeat("界", 120)+"…\nState    finished\nStage    finished\nProgress 0/0 · 0 blocked\nReason   Session finished\nProject  ader\nBranch   feature\\x1b[2J\nTree     tree\\nlabel\nStarted  "+stamp+"\nActivity 2026-12-26T12:00:01.123456Z\nFinished 2026-12-26T12:00:01.123456Z\n" {
		t.Errorf("finished text %q", got)
	}
	var result struct {
		SessionID  string `json:"session_id"`
		State      string
		FinishedAt string `json:"finished_at"`
		Issue      struct{ Kind, Value string }
	}
	if err := json.Unmarshal([]byte(output(t, cmd("session-status", "--session-id", id, "--json"))), &result); err != nil || result.SessionID != id || result.State != "finished" || result.FinishedAt != "2026-12-26T12:00:01.123456Z" || result.Issue.Kind != "file" || result.Issue.Value != issue {
		t.Fatalf("status %+v: %v", result, err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM sessions WHERE finished_at IS NOT NULL").Scan(&count); err != nil || count != 1 {
		t.Errorf("finished rows %d: %v", count, err)
	}
	if err := db.QueryRow("SELECT (SELECT count(*) FROM projects)+(SELECT count(*) FROM events)+(SELECT count(*) FROM command_invocations)").Scan(&count); err != nil || count != 15 {
		t.Errorf("other rows %d: %v", count, err)
	}
	output(t, cmd("server-stop"))
}
