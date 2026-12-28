package dashboard_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/adrg/xdg"
	"github.com/volkovku/wip/internal/password"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/dashboard"
	"github.com/volkovku/wip/internal/server/store"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return fn(r)
}

func decisionTag(page string) string {
	_, tail, _ := strings.Cut(page, `data-decision="`)
	tag, _, _ := strings.Cut(tail, `"`)
	return tag
}

func TestPlanTranslation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", home+"/data")
	t.Setenv("XDG_CONFIG_HOME", home+"/config")
	xdg.Reload()
	t.Cleanup(xdg.Reload)
	ctx := t.Context()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	params := rpc.StartParams{ProjectID: "private", Issue: rpc.Issue{Kind: "prompt", Value: "secret"}, Branch: "main", WorkingTree: "/missing"}
	raw, err := store.StartSession(db)(ctx, params, time.Now())
	var session rpc.StartResult
	if err != nil || json.Unmarshal(raw, &session) != nil {
		t.Fatalf("start session: %v", err)
	}
	input := rpc.PlanImportParams{SessionID: session.SessionID, Markdown: "# Hello world\n## Task 1 Private task\n"}
	if _, err := store.ImportPlan(db, time.Now)(ctx, input, time.Now(), json.RawMessage("1")); err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:1234"
	const origin = "http://" + host
	path := origin + "/dashboard/session/" + session.SessionID + "/plan"
	if err := password.Set([]byte("private password")); err != nil {
		t.Fatal(err)
	}
	calls, status := 0, http.StatusOK
	provider := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		defer r.Body.Close()
		body, err := io.ReadAll(r.Body)
		const target = "https://translate.google.com/translate_a/single?client=gtx&sl=auto&tl=ru&dt=t"
		if err != nil || r.Method != "POST" || r.URL.String() != target || string(body) != "q=Hello+world%0A%0APrivate+task" ||
			r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.Header.Get("Authorization") != "" ||
			r.Header.Get("Cookie") != "" || r.Header.Get("Referer") != "" || r.Header.Get("Origin") != "" {
			t.Errorf("unexpected provider request: %s %s %q", r.Method, r.URL, body)
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://example.invalid/"}},
			Body: io.NopCloser(strings.NewReader(`[[["Привет, ","Hello "],["<img>\n\n","world\n\n"],["Задача","Private task"]],null,"en"]`))}, nil
	})
	configureTranslation(t, googleConfig)
	view, err := dashboard.NewWithTransport(host, db, make(chan struct{}), provider)
	if err != nil {
		t.Fatal(err)
	}
	send := func(r *http.Request, want int) string {
		t.Helper()
		w := httptest.NewRecorder()
		view.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s %s: got %d, want %d", r.Method, r.URL, w.Code, want)
		}
		return w.Body.String()
	}
	var tag string
	for _, query := range []string{"", "?revision=1"} {
		r := httptest.NewRequest("GET", path+query, nil)
		r.SetBasicAuth("wip", "private password")
		page := send(r, 200)
		tag = decisionTag(page)
		for _, part := range []string{"<h1>Hello world</h1>", "Revision 1", "Original", "Русский", "Google Translate", "Task 1 Private task"} {
			if !strings.Contains(page, part) {
				t.Errorf("preview missing %q", part)
			}
		}
	}
	request := func(query, body string) *http.Request {
		r := httptest.NewRequest("POST", path+query, strings.NewReader(body))
		r.SetBasicAuth("wip", "private password")
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Wip-Translate", "ru")
		r.Header.Set("X-Wip-Decision", tag)
		r.AddCookie(&http.Cookie{Name: "private", Value: "secret"})
		return r
	}
	const selected = "?revision=1"
	for _, query := range []string{"", "?revision=latest", "?revision=0", "?revision=1&revision=2", selected + "&url=https://example.invalid/"} {
		send(request(query, ""), 400)
	}
	send(request("?revision=2", ""), 404)
	send(request(selected, "text=custom"), 400)
	for _, test := range []struct{ header, value string }{
		{"Origin", ""}, {"Origin", "https://example.invalid"}, {"Sec-Fetch-Site", "cross-site"}, {"X-Wip-Translate", ""},
	} {
		r := request(selected, "")
		r.Header.Set(test.header, test.value)
		send(r, 403)
	}
	r := request(selected, "")
	r.Header.Del("Authorization")
	send(r, 401)
	if calls != 0 {
		t.Fatalf("provider contacted %d times before selection", calls)
	}
	status = http.StatusFound
	if failure := send(request(selected, ""), 502); calls != 1 || strings.Contains(failure, "Hello world") {
		t.Errorf("redirect or leaked text: calls=%d, failure=%q", calls, failure)
	}
	status = http.StatusOK
	got := send(request(selected, ""), 200)
	var translated string
	if err := json.Unmarshal([]byte(got), &translated); err != nil || !strings.Contains(translated, "<h1>Привет, &lt;img&gt;</h1>") || strings.Contains(translated, "<img>") {
		t.Errorf("unsafe or unexpected translation: %q", got)
	}
	status = http.StatusTooManyRequests
	r = request(selected, "")
	r.Header.Del("Authorization")
	send(r, 401)
	r = request(selected, "")
	r.Header.Set("Origin", "https://example.invalid")
	send(r, 403)
	if hit := send(request(selected, ""), 200); calls != 2 || hit != got {
		t.Fatalf("cache miss or unsafe content: calls=%d", calls)
	}
}

func TestPlanTranslationRevisions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", home+"/data")
	t.Setenv("XDG_CONFIG_HOME", home+"/config")
	xdg.Reload()
	t.Cleanup(xdg.Reload)
	ctx := t.Context()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	params := rpc.StartParams{ProjectID: "private", Issue: rpc.Issue{Kind: "prompt", Value: "secret"}, Branch: "main", WorkingTree: "/missing"}
	raw, err := store.StartSession(db)(ctx, params, time.Now())
	var session rpc.StartResult
	if err != nil || json.Unmarshal(raw, &session) != nil {
		t.Fatalf("start session: %v", err)
	}
	id := session.SessionID
	const source = "# Hello world\nKeep this.\n## Requirement 1\nSave the file.\n## Checks\n- go test ./...\n" +
		"## Task 3 Read the document\nOpen https://example.invalid/a.\n\n```go\nsecret()\n```\n\n" +
		"    hidden code\n\n``Run `private` now``\nID 22ef5205-913e-47c2-b43d-3e656a74e841\n" +
		"## Task 7 Open the selected file\nRun `go test ./...` in /work/demo.\n### Requires\n- 3\n" +
		"### Requirement 2\nKeep the order.\n### Criterion 1\nThe title is visible.\n### Examples\n  +---+\n  | X |\n### Checks\n- go vet ./...\n"
	check := func(_ json.RawMessage, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(store.ImportPlan(db, time.Now)(ctx, rpc.PlanImportParams{SessionID: id, Markdown: source}, time.Now(), json.RawMessage("1")))
	check(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 1}, time.Now(), json.RawMessage("2")))
	check(store.DraftPlan(db, time.Now)(ctx, id, time.Now(), json.RawMessage("3")))
	edit := func(goal string) {
		check(store.EditPlan(db, time.Now)(ctx, "plan.edit", rpc.PlanEdit{SessionID: id, Goal: &goal}, time.Now(), json.RawMessage("4"), 0))
	}
	edit("New goal")
	const origin = "http://127.0.0.1:1234"
	path := origin + "/dashboard/session/" + id + "/plan"
	calls := 0
	phrases := map[string]string{
		"Hello world": "Привет, мир", "New goal": "Новая цель", "Keep this.": "Сохраните это.",
		"Save the file.": "Сохраните файл.", "Read the document": "Прочтите документ",
		"Open": "Откройте", "Open the selected file": "Откройте выбранный файл",
		"Run": "Выполните", "in": "в", "Keep the order.": "Сохраните порядок.", "ID": "ID",
		"The title is visible.": "Заголовок виден.", "Clarify the title.": "Уточните заголовок.",
	}
	provider := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		calls++
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		text := r.Form.Get("q")
		var translated []string
		for _, phrase := range strings.Split(text, "\n\n") {
			word, ok := phrases[phrase]
			if !ok {
				t.Errorf("unexpected provider text %q", phrase)
			}
			translated = append(translated, word)
		}
		raw, err := json.Marshal([]any{[][]string{{strings.Join(translated, "\n\n"), text}}})
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})
	configureTranslation(t, googleConfig)
	view, err := dashboard.NewWithTransport(strings.TrimPrefix(origin, "http://"), db, make(chan struct{}), provider)
	if err != nil {
		t.Fatal(err)
	}
	translate := func(query string) string {
		tag := decisionTag(previewPage(t, view, path+query))
		return translatePreview(t, view, path+query, tag, 200)
	}
	want := func(doc string, parts ...string) {
		t.Helper()
		for _, part := range parts {
			_, tail, ok := strings.Cut(doc, part)
			if !ok {
				t.Errorf("missing %q in %s", part, doc)
				return
			}
			doc = tail
		}
	}
	latest := previewPage(t, view, path+"?revision=latest")
	want(latest, `data-revision="3"`, "New goal", "Revision 3 · Approval pending · Active revision 1")
	edit("Later edit")
	want(translatePreview(t, view, path+"?revision=3", decisionTag(latest), 200), "Новая цель", "Revision 3 · Approval pending · Active revision 1")
	decision := rpc.PlanDecisionParams{SessionID: id, Revision: 4, Reason: "Clarify the title."}
	check(store.RejectPlan(db, time.Now)(ctx, decision, time.Now(), json.RawMessage("5")))
	phrases["Later edit"] = "Поздняя правка"
	want(translate("?revision=4"), "Поздняя правка", "Approval rejected", "Уточните заголовок.")
	decision.Reason = ""
	check(store.DiscardPlan(db, time.Now)(ctx, decision, time.Now(), json.RawMessage("6")))
	read := func() store.Session {
		s, err := store.ReadSession(ctx, db, id, nil, true)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := read()
	want(translate("?revision=4"), "Поздняя правка", "Approval discarded")
	want(previewPage(t, view, path), `data-revision="1"`, "Hello world", "Approval approved")
	first := translate("?revision=1")
	beforeReopen := calls
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	view, err = dashboard.NewWithTransport(strings.TrimPrefix(origin, "http://"), db, nil, provider)
	if err != nil {
		t.Fatal(err)
	}
	if repeated := translate("?revision=1"); repeated != first || calls != beforeReopen {
		t.Fatal("translation did not survive database reopen")
	}
	want(translate("?revision=1"), "<h1>Привет, мир</h1>", "Approval approved", "Сохраните это.", "Сохраните файл.",
		"- go test ./...", "Задача 3 Прочтите документ", "Откройте https://example.invalid/a.", "```go\nsecret()\n```",
		"    hidden code", "``Run `private` now``", "ID 22ef5205-913e-47c2-b43d-3e656a74e841",
		"Задача 7 Откройте выбранный файл", "Выполните `go test ./...` в /work/demo.", "Требуется", "Задача 3",
		"Сохраните порядок.", "Заголовок виден.", "  &#43;---&#43;\n  | X |", "- go vet ./...")
	if !reflect.DeepEqual(before, read()) {
		t.Error("dashboard changed workflow or command log")
	}
}

func TestPlanTranslationBatches(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", home+"/data")
	t.Setenv("XDG_CONFIG_HOME", home+"/config")
	xdg.Reload()
	t.Cleanup(xdg.Reload)
	ctx := t.Context()
	db, err := store.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	params := rpc.StartParams{ProjectID: "demo", Issue: rpc.Issue{Kind: "prompt", Value: "secret"}, Branch: "main", WorkingTree: "/missing"}
	raw, err := store.StartSession(db)(ctx, params, time.Now())
	var session rpc.StartResult
	if err != nil || json.Unmarshal(raw, &session) != nil {
		t.Fatalf("start session: %v", err)
	}
	const sentence = "Open the file. "
	paragraph := strings.Repeat(sentence, 269) + "Check the title."
	unicode := strings.Repeat("界", 1400)
	source := "# Hello world\n" + paragraph + "\n\n" + paragraph + "\n## Task 1 Read the document\n" + unicode
	input := rpc.PlanImportParams{SessionID: session.SessionID, Markdown: source}
	if _, err := store.ImportPlan(db, time.Now)(ctx, input, time.Now(), json.RawMessage("1")); err != nil {
		t.Fatal(err)
	}
	const origin = "http://127.0.0.1:1234"
	path := origin + "/dashboard/session/" + session.SessionID + "/plan?revision=1"
	calls := 0
	var failure string
	provider := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		calls++
		query := r.Form.Get("q")
		if len(query) > 4000 || !utf8.ValidString(query) {
			t.Errorf("invalid query size or encoding: %d bytes", len(query))
		}
		if _, ok := r.Context().Deadline(); !ok {
			t.Error("unbounded provider call")
		}
		reply := func(code int, body string) (*http.Response, error) {
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
		}
		if calls == 2 {
			switch failure {
			case "offline":
				return nil, errors.New("offline: secret")
			case "timeout":
				return nil, context.DeadlineExceeded
			case "rate limit":
				return reply(429, "secret")
			case "malformed":
				return reply(200, "{")
			case "partial":
				return reply(200, `[[["Часть","Open"]]]`)
			case "oversized":
				return reply(200, `[[["Часть","Open"]]]`+strings.Repeat(" ", 1<<20))
			}
		}
		translated := strings.NewReplacer("Hello world", "Привет, мир", sentence, "Откройте файл. ", "Open the file.", "Откройте файл.", "Check the title.", "Проверьте заголовок.", "Read the document", "Прочтите документ").Replace(query)
		data, err := json.Marshal([]any{[][]string{{translated, query}}})
		if err != nil {
			t.Fatal(err)
		}
		return reply(200, string(data))
	})
	configureTranslation(t, googleConfig)
	view, err := dashboard.NewWithTransport(strings.TrimPrefix(origin, "http://"), db, make(chan struct{}), provider)
	if err != nil {
		t.Fatal(err)
	}
	var tag string
	send := func(method string, code int) string {
		t.Helper()
		calls = 0
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Wip-Translate", "ru")
		r.Header.Set("X-Wip-Decision", tag)
		w := httptest.NewRecorder()
		view.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s: got %d, want %d", failure, w.Code, code)
		}
		return w.Body.String()
	}
	original := send("GET", 200)
	tag = decisionTag(original)
	for _, mode := range []string{"offline", "timeout", "rate limit", "malformed", "partial", "oversized"} {
		failure = mode
		if body := send("POST", 502); calls != 2 || strings.Contains(body, "secret") || strings.Contains(body, "Привет") {
			t.Fatalf("%s: calls=%d, response=%q", mode, calls, body)
		}
		if send("GET", 200) != original || calls != 0 {
			t.Fatal("original changed or retried automatically")
		}
	}
	failure = ""
	var translated string
	if err := json.Unmarshal([]byte(send("POST", 200)), &translated); err != nil {
		t.Fatal(err)
	}
	want := strings.Repeat("Откройте файл. ", 269) + "Проверьте заголовок."
	if calls < 4 || calls > 6 || !strings.Contains(translated, "<pre>"+want+"\n\n"+want+"</pre>") ||
		!strings.Contains(translated, "<pre>"+unicode+"</pre>") || !strings.Contains(translated, "Задача 1 Прочтите документ") {
		t.Errorf("incomplete or duplicated translation, calls=%d", calls)
	}
}
