package dashboard_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/dashboard"
	"github.com/volkovku/wip/internal/server/store"
)

func translationFixture(t *testing.T, markdown string, provider http.RoundTripper) (*dashboard.Dashboard, *sql.DB, string, string) {
	t.Helper()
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
	t.Cleanup(func() { db.Close() })
	params := rpc.StartParams{ProjectID: "demo", Issue: rpc.Issue{Kind: "prompt", Value: "test"}, Branch: "main", WorkingTree: "/missing"}
	raw, err := store.StartSession(db)(ctx, params, time.Now())
	var session rpc.StartResult
	if err != nil || json.Unmarshal(raw, &session) != nil {
		t.Fatalf("start session: %v", err)
	}
	input := rpc.PlanImportParams{SessionID: session.SessionID, Markdown: markdown}
	if _, err := store.ImportPlan(db, time.Now)(ctx, input, time.Now(), json.RawMessage("1")); err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:1234"
	if provider != nil {
		configureTranslation(t, googleConfig)
	}
	view, err := dashboard.NewWithTransport(host, db, make(chan struct{}), provider)
	if err != nil {
		t.Fatal(err)
	}
	path := "http://" + host + "/dashboard/session/" + session.SessionID + "/plan?revision=1"
	return view, db, session.SessionID, path
}

func previewPage(t *testing.T, view http.Handler, path string) string {
	t.Helper()
	w := httptest.NewRecorder()
	view.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	return w.Body.String()
}

func translatePreview(t *testing.T, view http.Handler, path, tag string, want int) string {
	t.Helper()
	r := httptest.NewRequest("POST", path, nil)
	r.Header.Set("Origin", "http://"+r.Host)
	r.Header.Set("X-Wip-Translate", "ru")
	r.Header.Set("X-Wip-Decision", tag)
	w := httptest.NewRecorder()
	class := "HTTP response"
	ctx := dashboard.WithTranslationDiagnostics(r.Context(), func(value string) { class = value })
	start := time.Now()
	view.ServeHTTP(w, r.WithContext(ctx))
	elapsed := time.Since(start)
	if w.Code != want {
		t.Fatalf("translate preview phase=POST class=%s elapsed=%s got %d, want %d", class, elapsed, w.Code, want)
	}
	if want != 200 {
		return w.Body.String()
	}
	var result string
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestPlanTranslationDecision(t *testing.T) {
	calls := 0
	provider := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		defer r.Body.Close()
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		query := r.Form.Get("q")
		data, err := json.Marshal([]any{[][]string{{query, query}}})
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
	})
	view, db, id, path := translationFixture(t, "# Hello world\n## Task 1 Read the document\n", provider)
	pending := previewPage(t, view, path)
	if !strings.Contains(pending, "Approval pending") {
		t.Fatal("expected pending plan")
	}
	reject := func(reason string) {
		t.Helper()
		decision := rpc.PlanDecisionParams{SessionID: id, Revision: 1, Reason: reason}
		if _, err := store.RejectPlan(db, time.Now)(t.Context(), decision, time.Now(), json.RawMessage("2")); err != nil {
			t.Fatal(err)
		}
	}
	stale := func(page string) {
		t.Helper()
		result := translatePreview(t, view, path, decisionTag(page), 409)
		if calls != 0 || !strings.Contains(result, "Refresh") {
			t.Fatalf("stale request reached provider or lacked guidance: %d %q", calls, result)
		}
	}
	reject("First reason")
	stale(pending)
	rejected := previewPage(t, view, path)
	if !strings.Contains(rejected, "First reason") {
		t.Fatal("missing reason")
	}
	reject("Changed reason")
	stale(rejected)
	stale("")
	current := previewPage(t, view, path)
	result := translatePreview(t, view, path, decisionTag(current), 200)
	if calls != 1 || !strings.Contains(result, "Changed reason") || strings.Contains(result, "First reason") {
		t.Fatal("current decision was not translated")
	}
}

func translateDescription(t *testing.T, description, expectedQuery, translated string) string {
	t.Helper()
	provider := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		query := r.Form.Get("q")
		if query != expectedQuery {
			t.Errorf("provider got %q, want %q", query, expectedQuery)
		}
		data, err := json.Marshal([]any{[][]string{{translated, query}}})
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
	})
	view, _, _, path := translationFixture(t, "# Hello world\n## Task 1 Read the document\n"+description, provider)
	page := previewPage(t, view, path)
	if !strings.Contains(page, "Read the document") {
		t.Fatal("missing source task")
	}
	return translatePreview(t, view, path, decisionTag(page), 200)
}

func TestPlanTranslationLiterals(t *testing.T) {
	const description = `Open https://example.org/o'connor and "/work/Release Notes" then 'docs/Plan Draft.md' and "C:\Private Data\draft.txt".`
	const query = "Hello world\n\nRead the document\n\nOpen\n\nand\n\nthen\n\nand"
	const translated = "Привет, мир\n\nПрочтите документ\n\nОткройте\n\nи\n\nзатем\n\nи"
	got := translateDescription(t, description, query, translated)
	const want = `<pre>Откройте https://example.org/o&#39;connor и &#34;/work/Release Notes&#34; затем &#39;docs/Plan Draft.md&#39; и &#34;C:\Private Data\draft.txt&#34;.</pre>`
	if !strings.Contains(got, want) {
		t.Errorf("changed literals: %s", got)
	}
	const source = `Open "Project Files/Release Notes" and 'Project Files\Release Notes'. Read /work/O'Connor now and check notes/O'Connor.txt or O'Connor/notes. Don't edit "plain text" or 'ordinary prose'.`
	const request = "Hello world\n\nRead the document\n\nOpen\n\nand\n\n. Read\n\nnow and check\n\nor\n\nDon't edit \"plain text\" or 'ordinary prose'."
	const response = "Привет, мир\n\nПрочтите документ\n\nОткройте\n\nи\n\n. Прочтите\n\nсейчас и проверьте\n\nили\n\nНе меняйте \"обычный текст\" или 'обычную прозу'."
	got = translateDescription(t, source, request, response)
	const expected = `<pre>Откройте &#34;Project Files/Release Notes&#34; и &#39;Project Files\Release Notes&#39;. Прочтите /work/O&#39;Connor сейчас и проверьте notes/O&#39;Connor.txt или O&#39;Connor/notes. Не меняйте &#34;обычный текст&#34; или &#39;обычную прозу&#39;.</pre>`
	if !strings.Contains(got, expected) {
		t.Errorf("changed path or prose: %s", got)
	}
	const mixed = `Read "plain text" in /work/O'Connor and "more words" in 'Project Files/Release Notes'.`
	const mixedQuery = "Hello world\n\nRead the document\n\nRead \"plain text\" in\n\nand \"more words\" in"
	const mixedResponse = "Привет, мир\n\nПрочтите документ\n\nЧитайте \"обычный текст\" в\n\nи \"другие слова\" в"
	got = translateDescription(t, mixed, mixedQuery, mixedResponse)
	if !strings.Contains(got, `<pre>Читайте &#34;обычный текст&#34; в /work/O&#39;Connor и &#34;другие слова&#34; в &#39;Project Files/Release Notes&#39;.</pre>`) {
		t.Errorf("changed quoted prose around paths: %s", got)
	}
	const multiline = "Open this directory.\n\n\"Project Files/Release Notes\"\n--preview\n-r\n" +
		"Use on-demand translation.\n\n- (\"Project Files/Next Notes\")\n- 'Windows Files\\Private Notes'\n" +
		"Pick: \"A Folder/Item One\",\"B Folder/Item Two\"\n" +
		"\"Root A/Leaf One\"\"Root B/Leaf Two\"\nKeep this text."
	const multilineQuery = "Hello world\n\nRead the document\n\nOpen this directory.\n\nUse on-demand translation.\n\nPick:\n\nKeep this text."
	const multilineResponse = "Привет, мир\n\nПрочтите документ\n\nОткройте этот каталог.\n\nИспользуйте перевод по запросу.\n\nВыберите:\n\nСохраните этот текст."
	got = translateDescription(t, multiline, multilineQuery, multilineResponse)
	const multilineExpected = "Откройте этот каталог.\n\n&#34;Project Files/Release Notes&#34;\n--preview\n-r\n" +
		"Используйте перевод по запросу.\n\n- (&#34;Project Files/Next Notes&#34;)\n- &#39;Windows Files\\Private Notes&#39;\n" +
		"Выберите: &#34;A Folder/Item One&#34;,&#34;B Folder/Item Two&#34;\n" +
		"&#34;Root A/Leaf One&#34;&#34;Root B/Leaf Two&#34;\nСохраните этот текст."
	if !strings.Contains(got, "<pre>"+multilineExpected+"</pre>") {
		t.Errorf("changed multiline literals or prose: %s", got)
	}
	const flags = "Read on-demand.\n\n--preview mode\n\n-r option\n\n**\"New Folder/Saved Items\"**\n" +
		"Use (\"Local Files/Draft Notes\") and \"Next Files/More Notes\"."
	const flagsQuery = "Hello world\n\nRead the document\n\nRead on-demand.\n\nmode\n\noption\n\nUse\n\n) and"
	const flagsResponse = "Привет, мир\n\nПрочтите документ\n\nЧитайте по запросу.\n\nрежим\n\nфлаг\n\nИспользуйте\n\n) и"
	got = translateDescription(t, flags, flagsQuery, flagsResponse)
	const flagsExpected = "Читайте по запросу.\n\n--preview режим\n\n-r флаг\n\n**&#34;New Folder/Saved Items&#34;**\n" +
		"Используйте (&#34;Local Files/Draft Notes&#34;) и &#34;Next Files/More Notes&#34;."
	if !strings.Contains(got, "<pre>"+flagsExpected+"</pre>") {
		t.Errorf("changed flags or markup: %s", got)
	}
}

func TestPlanTranslationHyphen(t *testing.T) {
	const description = "Use on-demand translation with --preview and -r on a read-only page."
	const query = "Hello world\n\nRead the document\n\nUse on-demand translation with\n\nand\n\non a read-only page."
	const translated = "Привет, мир\n\nПрочтите документ\n\nИспользуйте перевод по запросу с\n\nи\n\nна странице для чтения."
	got := translateDescription(t, description, query, translated)
	if !strings.Contains(got, "<pre>Используйте перевод по запросу с --preview и -r на странице для чтения.</pre>") {
		t.Errorf("hyphenated prose or flags changed: %s", got)
	}
}

func TestPlanTranslationFence(t *testing.T) {
	const query = "Hello world\n\nRead the document\n\nRead\n\nnow"
	const translated = "Привет, мир\n\nПрочтите документ\n\nЧитайте\n\nсейчас"
	for _, test := range []struct{ name, source, want string }{
		{"implicit", "> ~~~go\n> run()\nRead `demo` now", "&gt; ~~~go\n&gt; run()\nЧитайте `demo` сейчас"},
		{"nested", "> > ```go\n> > private()\n> > ```\nRead `demo` now", "&gt; &gt; ```go\n&gt; &gt; private()\n&gt; &gt; ```\nЧитайте `demo` сейчас"},
		{"empty", "~~~private\n~~~\nRead `demo` now", "~~~private\n~~~\nЧитайте `demo` сейчас"},
		{"empty nested", "> > ~~~private\n> > ~~~\nRead `demo` now", "&gt; &gt; ~~~private\n&gt; &gt; ~~~\nЧитайте `demo` сейчас"},
		{"list", "- ~~~go\n  run()\n  ~~~\nRead `demo` now", "- ~~~go\n  run()\n  ~~~\nЧитайте `demo` сейчас"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := translateDescription(t, test.source, query, translated)
			if !strings.Contains(got, "<pre>"+test.want+"</pre>") {
				t.Errorf("changed code or prose: %s", got)
			}
		})
	}
}

func TestPlanTranslationDiagnostics(t *testing.T) {
	provider := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, context.DeadlineExceeded
	})
	view, _, _, path := translationFixture(t, "# Check the text\n## Task 1 Read the text\n", provider)
	page := previewPage(t, view, path)
	r := httptest.NewRequest("POST", path, nil)
	r.Header.Set("Origin", "http://"+r.Host)
	r.Header.Set("X-Wip-Translate", "ru")
	r.Header.Set("X-Wip-Decision", decisionTag(page))
	var class string
	ctx := dashboard.WithTranslationDiagnostics(r.Context(), func(value string) { class = value })
	w := httptest.NewRecorder()
	view.ServeHTTP(w, r.WithContext(ctx))
	if w.Code != 502 || w.Body.String() != "Translation unavailable\n" || class != "worker deadline" {
		t.Fatalf("translation status %d, class %q", w.Code, class)
	}
}
