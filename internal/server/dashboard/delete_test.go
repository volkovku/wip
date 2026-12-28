package dashboard_test

import (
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
