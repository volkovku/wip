package dashboard_test

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestDeleteSessionRollback(t *testing.T) {
	view, db, _, plan := translationFixture(t, "# Visible goal\n## Task 1 Preserve this task\n", nil)
	path := strings.TrimSuffix(plan, "/plan?revision=1")
	dialog := previewPage(t, view, path+"/delete")
	token := regexp.MustCompile(`name="confirmation" value="([^"]+)"`).FindStringSubmatch(dialog)
	if token == nil {
		t.Fatal("missing confirmation")
	}
	before := previewPage(t, view, path+"/activity?view=commands")
	// Simulate a failure late in the transaction, after dependent records have changed.
	if _, err := db.Exec("CREATE TRIGGER fail_delete BEFORE DELETE ON projects BEGIN SELECT RAISE(ABORT,'abort'); END"); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", path+"/delete", strings.NewReader(url.Values{"confirmation": {token[1]}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "http://"+r.Host)
	w := httptest.NewRecorder()
	view.ServeHTTP(w, r)
	if w.Code != 503 || !strings.Contains(w.Body.String(), "try again") {
		t.Fatalf("expected actionable error, got %d %q", w.Code, w.Body.String())
	}
	if got := previewPage(t, view, path+"/activity?view=commands"); got != before {
		t.Fatal("session changed after failed delete")
	}
	if got := previewPage(t, view, plan); !strings.Contains(got, "Preserve this task") {
		t.Fatal("lost task")
	}
}

func TestBulkDeleteRollback(t *testing.T) {
	view, db, first, plan := translationFixture(t, "# Visible goal\n## Task 1 Preserve this task\n", nil)
	other := anotherPlan(t, db, "# Other\n## Task 1 Second\n")
	second := strings.Split(other, "/session/")[1][:36]
	target := strings.Split(plan, "/session/")[0] + "/delete"
	values := url.Values{"session": {first, second}}
	post := func(want int) string {
		t.Helper()
		r := httptest.NewRequest("POST", target, strings.NewReader(values.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "http://"+r.Host)
		w := httptest.NewRecorder()
		view.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d, want %d", w.Code, want)
		}
		return w.Body.String()
	}
	token := regexp.MustCompile(`name="confirmation" value="([^"]+)"`).FindStringSubmatch(post(200))
	if token == nil {
		t.Fatal("missing confirmation")
	}
	values.Set("confirmation", token[1])
	if _, err := db.Exec("CREATE TRIGGER fail_second BEFORE DELETE ON sessions WHEN OLD.session_id='" + second + "' BEGIN SELECT RAISE(ABORT,'abort'); END"); err != nil {
		t.Fatal(err)
	}
	post(503)
	if got := previewPage(t, view, plan); !strings.Contains(got, "Preserve this task") {
		t.Fatal("first deletion was not rolled back")
	}
	if got := previewPage(t, view, other); !strings.Contains(got, "Second") {
		t.Fatal("second plan was lost")
	}
}

func TestBulkDeleteSize(t *testing.T) {
	view, _, _, plan := translationFixture(t, "# Goal\n## Task 1 First\n", nil)
	target := strings.Split(plan, "/session/")[0] + "/delete"
	values := url.Values{}
	for n := 0; n < 1455; n++ {
		values.Add("session", fmt.Sprintf("00000000-0000-4000-8000-%012x", n))
	}
	for _, want := range []int{400, 409} {
		r := httptest.NewRequest("POST", target, strings.NewReader(values.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", "http://"+r.Host)
		w := httptest.NewRecorder()
		view.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("preview of %d sessions: got %d, want %d", len(values["session"]), w.Code, want)
		}
		values["session"] = values["session"][:1454]
	}
}
