package dashboard_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func googleReply(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	if err := r.ParseForm(); err != nil {
		return nil, err
	}
	q := r.Form.Get("q")
	translated := strings.NewReplacer("Hello world", "Привет, мир", "Read the book", "Прочтите книгу", "First reason", "Первое замечание", "New reason", "Новое замечание").Replace(q)
	data, err := json.Marshal([]any{[][]string{{translated, q}}})
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
}

func anotherPlan(t *testing.T, db *sql.DB, markdown string) string {
	t.Helper()
	ctx := t.Context()
	params := rpc.StartParams{ProjectID: "demo", Issue: rpc.Issue{Kind: "prompt", Value: "new"}, Branch: "main", WorkingTree: "/missing"}
	raw, err := store.StartSession(db)(ctx, params, time.Now())
	var session rpc.StartResult
	if err != nil || json.Unmarshal(raw, &session) != nil {
		t.Fatalf("new session: %v", err)
	}
	input := rpc.PlanImportParams{SessionID: session.SessionID, Markdown: markdown}
	if _, err := store.ImportPlan(db, time.Now)(ctx, input, time.Now(), json.RawMessage("1")); err != nil {
		t.Fatal(err)
	}
	return "http://127.0.0.1:1234/dashboard/session/" + session.SessionID + "/plan?revision=1"
}

const samePlan = "# Hello world\n## Task 1 Read the book\n"

func TestPlanTranslationCacheDecision(t *testing.T) {
	var calls atomic.Int32
	var beforeReply func()
	provider := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if beforeReply != nil {
			beforeReply()
		}
		return googleReply(r)
	})
	d, db, id, path := translationFixture(t, samePlan, provider)
	ctx := t.Context()
	check := func(_ json.RawMessage, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	selectRussian := func(url string, wantCalls int32, fragments ...string) string {
		t.Helper()
		tag := decisionTag(previewPage(t, d, url))
		got := translatePreview(t, d, url, tag, 200)
		if calls.Load() != wantCalls {
			t.Fatalf("got %d calls, want %d", calls.Load(), wantCalls)
		}
		for _, s := range fragments {
			if !strings.Contains(got, s) {
				t.Fatalf("missing %q", s)
			}
		}
		return got
	}
	pending := decisionTag(previewPage(t, d, path))
	selectRussian(path, 1, "Approval pending", "Привет, мир")
	check(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 1}, time.Now(), json.RawMessage("2")))
	translatePreview(t, d, path, pending, 409)
	selectRussian(path, 1, "Approval approved", "Привет, мир")
	selectRussian(anotherPlan(t, db, samePlan), 2, "Approval pending")
	check(store.DraftPlan(db, time.Now)(ctx, id, time.Now(), json.RawMessage("3")))
	draft := strings.Replace(path, "revision=1", "revision=2", 1)
	selectRussian(draft, 3, "Approval pending", "Active revision 1")
	selectRussian(path, 3, "Approval approved")
	reject := func(reason string) error {
		_, err := store.RejectPlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 2, Reason: reason}, time.Now(), json.RawMessage("4"))
		return err
	}
	if err := reject("First reason"); err != nil {
		t.Fatal(err)
	}
	old := decisionTag(previewPage(t, d, draft))
	// Replace feedback between the outbound request and its response.
	beforeReply = func() {
		if err := reject("New reason"); err != nil {
			t.Error(err)
		}
	}
	if msg := translatePreview(t, d, draft, old, 409); !strings.Contains(msg, "Refresh") {
		t.Fatal("missing refresh prompt")
	}
	beforeReply = nil
	translatePreview(t, d, draft, old, 409)
	got := selectRussian(draft, 5, "Новое замечание", "Approval rejected")
	if strings.Contains(got, "Первое замечание") {
		t.Fatal("old reason reused")
	}
	selectRussian(draft, 5, "Новое замечание")
}

func translationRequest(ctx context.Context, path, tag string) *http.Request {
	r := httptest.NewRequestWithContext(ctx, "POST", path, nil)
	r.Header.Set("Origin", "http://"+r.Host)
	r.Header.Set("X-Wip-Translate", "ru")
	r.Header.Set("X-Wip-Decision", tag)
	return r
}

func TestPlanTranslationCacheRecovery(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var calls atomic.Int32
	provider := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			cancel()
		}
		return googleReply(r)
	})
	d, db, _, path := translationFixture(t, samePlan, provider)
	original := previewPage(t, d, path)
	tag := decisionTag(original)
	w := httptest.NewRecorder()
	d.ServeHTTP(w, translationRequest(ctx, path, tag))
	if w.Code == 200 || previewPage(t, d, path) != original {
		t.Fatal("cancelled translation changed original")
	}
	got := translatePreview(t, d, path, tag, 200)
	if calls.Load() != 2 || !strings.Contains(got, "Прочтите книгу") {
		t.Fatal("cancelled translation reused")
	}
	for i, damage := range []string{
		`UPDATE plan_translations SET parts='["Wrong","Task"]'`,
		`UPDATE plan_translations SET format=999`,
		`UPDATE plan_translations SET provider='other' WHERE format=1`,
		`UPDATE plan_translations SET model='old-model' WHERE provider='Google Translate' AND format=1`,
	} {
		if _, err := db.ExecContext(t.Context(), damage); err != nil {
			t.Fatal(err)
		}
		if retry := translatePreview(t, d, path, tag, 200); retry != got || calls.Load() != int32(i+3) {
			t.Fatalf("did not repair %q", damage)
		}
	}
}

func TestPlanTranslationConcurrent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		release := make(chan struct{})
		var hold atomic.Bool
		provider := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			if hold.Load() {
				select {
				case <-r.Context().Done():
					r.Body.Close()
					return nil, r.Context().Err()
				case <-release:
				}
			}
			return googleReply(r)
		})
		d, db, _, cached := translationFixture(t, samePlan, provider)
		saved := decisionTag(previewPage(t, d, cached))
		first := translatePreview(t, d, cached, saved, 200)
		if !strings.Contains(first, "Привет, мир") || calls.Load() != 1 {
			t.Fatal("failed to prime cached plan")
		}
		// An unbroken 5000-byte paragraph requires exactly two provider batches.
		long := anotherPlan(t, db, samePlan+strings.Repeat("x", 5000))
		independent := anotherPlan(t, db, samePlan)
		request := func(ctx context.Context, path string) (*httptest.ResponseRecorder, <-chan struct{}) {
			r := translationRequest(ctx, path, decisionTag(previewPage(t, d, path)))
			w := httptest.NewRecorder()
			done := make(chan struct{})
			go func() {
				defer close(done)
				d.ServeHTTP(w, r)
			}()
			synctest.Wait()
			return w, done
		}
		hold.Store(true)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		_, cancelled := request(ctx, long)
		second, secondDone := request(t.Context(), long)
		if calls.Load() != 2 {
			t.Errorf("two tabs started %d operations for one revision", calls.Load()-1)
		}
		cancel()
		synctest.Wait()
		<-cancelled
		other, otherDone := request(t.Context(), independent)
		if calls.Load() != 3 {
			t.Errorf("want one independent operation and one shared operation after cache fill, got %d calls", calls.Load())
		}
		hit, hitDone := request(t.Context(), cached)
		<-hitDone
		if hit.Code != 200 || !strings.Contains(hit.Body.String(), "Привет, мир") {
			t.Errorf("cache hit consumed a provider slot, HTTP %d", hit.Code)
		}
		close(release)
		// SQLite lock retries can leave a handler blocked on a timer. Wait
		// for the responses themselves before inspecting their bodies.
		<-secondDone
		<-otherDone
		if second.Code != 200 || other.Code != 200 || !strings.Contains(second.Body.String(), strings.Repeat("x", 5000)) || calls.Load() != 4 {
			t.Fatalf("shared completion lost or repeated: statuses %d %d, calls %d", second.Code, other.Code, calls.Load())
		}
		translatePreview(t, d, long, decisionTag(previewPage(t, d, long)), 200)
		if calls.Load() != 4 {
			t.Fatal("shared result was not cached")
		}
	})
}
