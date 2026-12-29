package dashboard_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

// Authentication, plan decisions and progress are live data, even when the
// translations came from an earlier request for this revision.
func TestApproveAndDeleteTranslatedPlan(t *testing.T) {
	calls := 0
	provider := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		text := r.Form.Get("q")
		translated := strings.NewReplacer("Read a book", "Прочитать книгу", "Open it", "Открыть").Replace(text)
		body, err := json.Marshal([]any{[][]string{{translated, text}}})
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})
	view, _, _, plan := translationFixture(t, "# Read a book\n## Task 1 Open it\n", provider)
	path := strings.TrimSuffix(plan, "/plan?revision=1")
	original := previewPage(t, view, plan)
	if !strings.Contains(original, `id="approve-plan"`) {
		t.Fatal("missing decision control")
	}
	first := translatePreview(t, view, plan, decisionTag(original), 200)
	if !strings.Contains(first, "Прочитать книгу") || !strings.Contains(first, "Approval pending") {
		t.Fatal("unexpected pending translation")
	}
	approve := httptest.NewRequest("POST", path+"/plan/approve?revision=1", nil)
	approve.Header.Set("Origin", "http://"+approve.Host)
	tag := regexp.MustCompile(`data-approval="([^"]+)"`).FindStringSubmatch(original)
	if tag == nil || tag[1] == decisionTag(original) {
		t.Fatal("approval and translation need independent bindings")
	}
	approve.Header.Set("X-Wip-Approve", tag[1])
	w := httptest.NewRecorder()
	view.ServeHTTP(w, approve)
	if w.Code != 204 {
		t.Fatalf("approve: %d %s", w.Code, w.Body.String())
	}
	translatePreview(t, view, plan, decisionTag(original), 409)
	current := previewPage(t, view, plan)
	if strings.Contains(current, `id="approve-plan"`) {
		t.Fatal("already approved")
	}
	second := translatePreview(t, view, plan, decisionTag(current), 200)
	if calls != 1 || !strings.Contains(second, "Прочитать книгу") || !strings.Contains(second, "Approval approved") || !strings.Contains(second, `data-progress="1"`) {
		t.Fatalf("cached text needs fresh approval and task status, got %d calls", calls)
	}
	dialog := previewPage(t, view, path+"/delete")
	token := regexp.MustCompile(`name="confirmation" value="([^"]+)"`).FindStringSubmatch(dialog)
	if token == nil {
		t.Fatal("missing deletion confirmation")
	}
	remove := httptest.NewRequest("POST", path+"/delete", strings.NewReader(url.Values{"confirmation": {token[1]}}.Encode()))
	remove.Header.Set("Origin", "http://"+remove.Host)
	remove.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	view.ServeHTTP(w, remove)
	if w.Code != 303 {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}
	translatePreview(t, view, plan, decisionTag(current), 404)
	if calls != 1 {
		t.Fatal("stale translation reached provider after deletion")
	}
}

// A long translation can span a task claim without changing the decision.
func TestTranslatedPlanRefreshesProgressBeforeRendering(t *testing.T) {
	var claim func() error
	provider := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		if err := claim(); err != nil {
			return nil, err
		}
		text := r.Form.Get("q")
		body, err := json.Marshal([]any{[][]string{{"Цель\n\nЧитать", text}}})
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})
	view, db, id, path := translationFixture(t, "# Goal\n## Task 1 Read\n", provider)
	request := json.RawMessage("1")
	if _, err := store.ApprovePlan(db, time.Now)(t.Context(), rpc.PlanDecisionParams{SessionID: id, Revision: 1}, time.Now(), request); err != nil {
		t.Fatal(err)
	}
	claim = func() error {
		_, err := store.StartTask(db, time.Now)(t.Context(), rpc.TaskStartParams{SessionID: id, TaskID: 1, Actor: "agent"}, time.Now(), request)
		return err
	}
	original := previewPage(t, view, path)
	rendered := translatePreview(t, view, path, decisionTag(original), 200)
	if !strings.Contains(rendered, "Читать") || !strings.Contains(rendered, "data-since=") || !strings.Contains(rendered, "Active ·") {
		t.Fatal("translated preview must include the task claim made during translation")
	}
}

func TestQuestionTranslation(t *testing.T) {
	provider := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		text := r.Form.Get("q")
		if strings.Contains(text, "Private answer") || !strings.Contains(text, "Where?") || !strings.Contains(text, "File") {
			t.Errorf("provider payload %q", text)
		}
		translated := strings.NewReplacer("Where?", "Где?", "File", "Файл").Replace(text)
		body, err := json.Marshal([]any{[][]string{{translated, text}}})
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})
	view, _, _, plan := translationFixture(t, "# Settings\n## Question 8 Where?\n- File\n- Memory\n", provider)
	page := previewPage(t, view, plan)
	tag := regexp.MustCompile(`data-answers="([^"]+)"`).FindStringSubmatch(page)
	if tag == nil {
		t.Fatal("missing answer binding")
	}
	if got := translatePreview(t, view, plan, decisionTag(page), 200); !strings.Contains(got, "Где?") || !strings.Contains(got, "Файл") {
		t.Fatal(got)
	}
	req := httptest.NewRequest("POST", strings.Replace(plan, "/plan?", "/plan/answers?", 1), strings.NewReader(`{"answers":[{"question_id":8,"text":"Private answer"}]}`))
	req.Header.Set("Origin", "http://"+req.Host)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Wip-Answers", tag[1])
	w := httptest.NewRecorder()
	view.ServeHTTP(w, req)
	if w.Code != 204 {
		t.Fatal(w.Code)
	}
	translatePreview(t, view, plan, decisionTag(page), 409)
	current := previewPage(t, view, plan)
	if got := translatePreview(t, view, plan, decisionTag(current), 200); !strings.Contains(got, "Private answer") || strings.Contains(got, "Submit answers") {
		t.Fatal(got)
	}
}
