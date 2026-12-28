package dashboard_test

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestDashboardPagination(t *testing.T) {
	view, db, id, path := translationFixture(t, "# Goal\n## Task 3 First\n## Task 4 Other\n", nil)
	base := strings.TrimSuffix(path, "/plan?revision=1") + "/activity"
	const now = "2026-10-28T07:00:00Z"
	instant, err := time.Parse(time.RFC3339, now)
	if err != nil {
		t.Fatal(err)
	}
	start := func(task int64) {
		t.Helper()
		_, err := store.StartStep(db, func() time.Time { return instant })(t.Context(), rpc.StepStartParams{SessionID: id, TaskID: &task, Name: "Check"}, instant, json.RawMessage("1"))
		if err != nil {
			t.Fatal(err)
		}
	}
	// Session creation and import occupy event and invocation IDs 1 and 2.
	tabs := []struct {
		query, marker string
		offset        int
	}{
		{"", "event-", 2}, {"&view=commands", "call-", 2}, {"&view=steps", "step-", 0},
	}
	read := func(url string) string {
		t.Helper()
		_, body, ok := strings.Cut(previewPage(t, view, url), `id="timeline"`)
		if !ok {
			t.Fatal("missing history")
		}
		return body
	}
	link := func(body, name string) string {
		t.Helper()
		m := regexp.MustCompile(`<a id="` + name + `" href="([^"]+)"`).FindStringSubmatch(body)
		if len(m) != 2 {
			t.Fatalf("missing link %s", name)
		}
		query, _, _ := strings.Cut(html.UnescapeString(m[1]), "#")
		if !strings.HasPrefix(query, "?") {
			t.Fatalf("link leaves Activity: %s", query)
		}
		return base + query
	}
	assertIDs := func(body, marker string, high, low int) {
		t.Helper()
		rows := regexp.MustCompile(`<article id="`+marker+`([0-9]+)"`).FindAllStringSubmatch(body, -1)
		if len(rows) != high-low+1 {
			t.Fatalf("%s %d rows, want %d..%d", marker, len(rows), high, low)
		}
		for i, row := range rows {
			if row[1] != strconv.Itoa(high-i) {
				t.Fatalf("%s row %d got %s want %d", marker, i, row[1], high-i)
			}
		}
	}
	require := func(body string, parts ...string) {
		t.Helper()
		for _, part := range parts {
			if !strings.Contains(body, part) {
				t.Fatalf("missing %q", part)
			}
		}
	}
	const first = `aria-disabled="true">Previous`
	const last = `aria-disabled="true">Next`
	initial := previewPage(t, view, base)
	require(initial, "Activity", "Goal", "demo", id, "Open", `aria-current="page">Timeline`, "All tasks", `value="50" selected`, `action="/dashboard/session/`+id+`/activity#timeline"`)
	for _, unwanted := range []string{`id="task-3"`, "Session agent reports", "Full plan", `id="step-`, `id="call-`} {
		if strings.Contains(initial, unwanted) {
			t.Errorf("unexpected content: %s", unwanted)
		}
	}
	require(initial, `href="?view=commands&amp;task=&amp;size=50&amp;at=2#call-2">Call #2`)
	require(read(base+"?view=commands&task=&size=50&at=2"), `id="call-2"`)
	for _, tab := range tabs {
		require(read(base+"?task=3"+tab.query), "0–0 of 0", first, last)
	}
	for range 50 {
		start(3)
	}
	for _, tab := range tabs {
		body := read(base + "?task=3" + tab.query)
		require(body, "1–50 of 50", first, last)
		assertIDs(body, tab.marker, 50+tab.offset, 1+tab.offset)
	}
	for range 69 {
		start(3)
	}
	for _, tab := range tabs[:2] {
		page1 := read(base + "?task=" + tab.query)
		assertIDs(page1, tab.marker, 121, 72)
		page2 := read(link(page1, "next-page"))
		assertIDs(page2, tab.marker, 71, 22)
		assertIDs(read(link(page2, "next-page")), tab.marker, 21, 1)
	}
	start(3)
	start(3)
	start(4)
	for _, tab := range tabs {
		t.Run(tab.marker, func(t *testing.T) {
			url := base + "?task=3" + tab.query
			one := read(url)
			require(one, "1–50 of 121", first, `id="page-size"`)
			if strings.Index(one, "1–50 of 121") > strings.Index(one, "<article") {
				t.Error("controls below list")
			}
			assertIDs(one, tab.marker, 121+tab.offset, 72+tab.offset)
			next := link(one, "next-page")
			two := read(next)
			require(two, "51–100 of 121")
			assertIDs(two, tab.marker, 71+tab.offset, 22+tab.offset)
			if tab.marker == "call-" {
				require(two, "121 calls")
			}
			three := read(link(two, "next-page"))
			require(three, "101–121 of 121", last)
			assertIDs(three, tab.marker, 21+tab.offset, 1+tab.offset)
			assertIDs(read(link(three, "prev-page")), tab.marker, 71+tab.offset, 22+tab.offset)
			_, sizes, _ := strings.Cut(one, `id="page-size"`)
			sizes, _, _ = strings.Cut(sizes, "</select>")
			if strings.Count(sizes, "<option") != 5 {
				t.Fatal("wrong number of page sizes")
			}
			for _, size := range []int{20, 50, 100, 250, 500} {
				choice := fmt.Sprintf(`value="%d"`, size)
				require(sizes, choice)
				sized := read(url + fmt.Sprintf("&size=%d", size))
				require(sized, choice+" selected")
				assertIDs(sized, tab.marker, 121+tab.offset, max(1, 122-size)+tab.offset)
				for _, name := range []string{"timeline-link", "commands-link", "steps-link"} {
					dest := link(sized, name)
					require(dest, "task=3", fmt.Sprintf("size=%d", size))
					if strings.Contains(dest, "older=") || strings.Contains(dest, "newer=") {
						t.Errorf("tab change keeps cursor: %s", dest)
					}
				}
			}
		})
	}
	for _, query := range []string{"?view=other", "?view=steps&view=steps", "?task=3&task=4", "?task=0", "?page=2&at=5", "?unknown=1", "?size=0", "?size=21", "?size=50&size=100", "?older=0", "?older=2&newer=1", "?page=-1", "?page=9223372036854775808"} {
		w := httptest.NewRecorder()
		view.ServeHTTP(w, httptest.NewRequest("GET", base+query, nil))
		if w.Code != 400 {
			t.Errorf("%s returned %d", query, w.Code)
		}
	}
	start(3)
	for _, tab := range tabs {
		url := base + "?task=3" + tab.query
		updated := read(url)
		require(updated, "1–50 of 122")
		require(updated, fmt.Sprintf(`id="%s%d"`, tab.marker, 123+tab.offset))
		old := read(url + fmt.Sprintf("&older=%d", 72+tab.offset))
		require(old, "52–101 of 122")
		assertIDs(old, tab.marker, 71+tab.offset, 22+tab.offset)
		assertIDs(read(link(old, "next-page")), tab.marker, 21+tab.offset, 1+tab.offset)
		previous := read(link(old, "prev-page"))
		assertIDs(previous, tab.marker, 121+tab.offset, 72+tab.offset)
		assertIDs(read(link(previous, "prev-page")), tab.marker, 123+tab.offset, 123+tab.offset)
	}
}
