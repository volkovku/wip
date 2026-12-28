package dashboard_test

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDashboardActivityAccess(t *testing.T) {
	view, _, _, path := translationFixture(t, "# Goal\n## Task 3 First\n", nil)
	session := strings.TrimSuffix(path, "/plan?revision=1")
	base := session + "/activity"
	for _, query := range []string{"?task=3&view=steps", "?task=&size=20&older=5", "?view=commands&at=2", "?size=100&newer=1", "?page=2"} {
		w := httptest.NewRecorder()
		view.ServeHTTP(w, httptest.NewRequest("GET", session+query, nil))
		if w.Code != 302 || w.Header().Get("Location") != strings.TrimPrefix(base, "http://127.0.0.1:1234")+query {
			t.Errorf("legacy query %q: status %d, location %q", query, w.Code, w.Header().Get("Location"))
		}
	}
	for _, tc := range []struct {
		method, url string
		want        int
	}{
		{"GET", strings.Replace(base, "/session/", "/session/invalid/", 1), 400},
		{"GET", "http://127.0.0.1:1234/dashboard/session/51a935b3-1f24-4832-92e4-712ce2504917/activity", 404},
		{"GET", session + "?view=steps&view=commands", 400},
		{"GET", session + "?page=2&older=1", 400},
		{"GET", session + "?view=other", 400},
		{"POST", base, 405},
	} {
		w := httptest.NewRecorder()
		view.ServeHTTP(w, httptest.NewRequest(tc.method, tc.url, nil))
		if w.Code != tc.want {
			t.Errorf("%s %s got %d, want %d", tc.method, tc.url, w.Code, tc.want)
		}
	}
}
