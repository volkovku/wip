package dashboard_test

import (
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/server/store"
)

func TestPlanTranslationOffline(t *testing.T) {
	for _, test := range []struct{ direction, text, want string }{
		{"ru", "The reader opens a new book.", "открывает новую книгу"},
		{"en", "Вчера мы читали книгу о космосе.", "read a book about space"},
	} {
		t.Run(test.direction, func(t *testing.T) {
			md := "# " + test.text + "\n## Task 1 " + test.text + "\nRun `echo hello` at /some/path or https://example.invalid\n### Examples\nKeep this unchanged.\n"
			view, db, _, path := translationFixture(t, md, nil)
			page := previewPage(t, view, path)
			if !strings.Contains(page, "LibreTranslate") || strings.Contains(page, "Google Translate") || !strings.Contains(page, test.text) {
				t.Fatal("default preview must identify local LibreTranslate and show the original")
			}
			if os.Getenv("WIP_VERIFY_EMBEDDED") != "1" {
				t.Skip("set WIP_VERIFY_EMBEDDED=1 after preparing the Linux runtime")
			}
			r := httptest.NewRequest("POST", path, nil)
			r.Header.Set("Origin", "http://"+r.Host)
			r.Header.Set("X-Wip-Translate", test.direction)
			r.Header.Set("X-Wip-Decision", decisionTag(page))
			w := httptest.NewRecorder()
			view.ServeHTTP(w, r)
			var html string
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &html) != nil {
				t.Fatalf("offline translation returned %d: %s", w.Code, w.Body.String())
			}
			for _, fragment := range []string{test.want, "`echo hello`", "/some/path", "https://example.invalid", "Keep this unchanged."} {
				if !strings.Contains(html, fragment) {
					t.Errorf("missing %q in result: %s", fragment, html)
				}
			}
			// With local execution disabled, only this language pair and model can hit.
			t.Setenv("TMPDIR", t.TempDir()+"/missing")
			post := func(target string, status int) {
				r := translationRequest(t.Context(), path, decisionTag(page))
				r.Header.Set("X-Wip-Translate", target)
				w := httptest.NewRecorder()
				view.ServeHTTP(w, r)
				if w.Code != status {
					t.Fatalf("%s: got %d, want %d", target, w.Code, status)
				}
			}
			post(test.direction, 200)
			post(map[string]string{"en": "ru", "ru": "en"}[test.direction], 502)
			if _, err := db.ExecContext(t.Context(), "UPDATE plan_translations SET model='retired'"); err != nil {
				t.Fatal(err)
			}
			post(test.direction, 502)
		})
	}
}

func TestPlanTranslationOfflineLimits(t *testing.T) {
	if os.Getenv("WIP_VERIFY_EMBEDDED") != "1" {
		t.Skip("set WIP_VERIFY_EMBEDDED=1 after preparing the Linux runtime")
	}
	const header = "# Check the text\n## Task 1 Read the text\n"
	// Pinned EN-to-RU model. Both sentences fit the dashboard byte limit.
	// The second fits the encoder, but reaches the decoder limit without EOS.
	for _, test := range []struct {
		name        string
		repetitions int
	}{
		{"input", 350},  // 1407 source tokens
		{"output", 125}, // 507 source tokens, 256 output tokens
	} {
		t.Run(test.name, func(t *testing.T) {
			text := "Check " + strings.Repeat("a red car, ", test.repetitions) + "but never delete the data."
			view, _, _, path := translationFixture(t, header+text+"\n", nil)
			page := previewPage(t, view, path)
			if !strings.Contains(page, text) {
				t.Fatal("missing original instruction")
			}
			tag := decisionTag(page)
			translatePreview(t, view, path, tag, 502)
			if previewPage(t, view, path) != page {
				t.Fatal("lost original after translation failed")
			}
			// A bad result cached on the first attempt could still succeed without a runtime.
			t.Setenv("TMPDIR", t.TempDir()+"/missing")
			translatePreview(t, view, path, tag, 502)
		})
	}
	t.Run("many sentences", func(t *testing.T) {
		text := strings.Repeat("Open the file. ", 270) + "The reader opens a new book."
		view, _, _, path := translationFixture(t, header+text+"\n", nil)
		page := previewPage(t, view, path)
		if !strings.Contains(page, text) {
			t.Fatal("missing original paragraph")
		}
		result := translatePreview(t, view, path, decisionTag(page), 200)
		if !strings.Contains(result, "открывает новую книгу.") {
			t.Fatal("missing final sentence of long paragraph")
		}
	})
}

func TestPlanTranslationOfflineLegacyCache(t *testing.T) {
	// This source hash and provider identity were recorded with the original
	// cache format. That worker could save incomplete results.
	const sentence = "The reader opens a new book."
	view, db, id, path := translationFixture(t, "# "+sentence+"\n## Task 1 "+sentence+"\n", nil)
	source, err := hex.DecodeString("e410e0b3672af7e99049c06bedb11274d17b0f1a4c13d27f4a2623dd86034369")
	if err != nil {
		t.Fatal(err)
	}
	key := store.TranslationKey{SessionID: id, Revision: 1, Source: [32]byte(source), From: "en", To: "ru", Provider: "LibreTranslate", Model: "LibreTranslate-1.11.0/Argos-1.12.1/models-1.9", Format: 1}
	if err := store.SaveTranslation(t.Context(), db, key, []string{"Читатель", "Читатель"}); err != nil {
		t.Fatal(err)
	}
	page := previewPage(t, view, path)
	t.Setenv("TMPDIR", t.TempDir()+"/missing")
	translatePreview(t, view, path, decisionTag(page), 502)
}
