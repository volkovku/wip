package dashboard_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/server/dashboard"
)

const googleConfig = `{"translation_provider":"google"}`

func configureTranslation(t *testing.T, data string) {
	t.Helper()
	dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "wip")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestPlanTranslationProvider(t *testing.T) {
	_, db, _, path := translationFixture(t, "# Private plan\n## Task 1 Read this\n", nil)
	calls := 0
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		r.Body.Close()
		return nil, http.ErrServerClosed
	})
	start := func() *dashboard.Dashboard {
		v, err := dashboard.NewWithTransport("127.0.0.1:1234", db, nil, transport)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	// No executable temporary directory. Local failures must never reach Google.
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	local := func() string {
		t.Helper()
		before := calls
		d := start()
		page := previewPage(t, d, path)
		if !strings.Contains(page, "LibreTranslate") || !strings.Contains(page, "Private plan") {
			t.Fatal("original must identify local provider")
		}
		translatePreview(t, d, path, decisionTag(page), 502)
		if calls != before || previewPage(t, d, path) != page {
			t.Fatal("failed local operation sent text or lost original")
		}
		return decisionTag(page)
	}
	stale := local()
	configureTranslation(t, googleConfig)
	google := start()
	configureTranslation(t, "{}")
	page := previewPage(t, google, path)
	if !strings.Contains(page, "Google Translate") || calls != 0 {
		t.Fatal("configuration must be read only on startup without submitting text")
	}
	translatePreview(t, google, path, stale, 409)
	translatePreview(t, google, path, decisionTag(page), 502)
	if calls != 1 {
		t.Fatalf("got %d Google requests", calls)
	}
	local()
	configureTranslation(t, `{"translation_provider":"libretranslate"}`)
	local()
	for _, config := range []string{`{"translation_provider":"other"}`, `{"translation_provider":null}`, `{"translation_provider":"google"} malformed`, `{"translation_provider":"libretranslate","translation_provider":"google"}`} {
		configureTranslation(t, config)
		d := start()
		page := previewPage(t, d, path)
		if !strings.Contains(page, "Private plan") || !strings.Contains(page, "Check translation_provider") {
			t.Fatal("expected readable original with configuration warning")
		}
		translatePreview(t, d, path, decisionTag(page), 502)
		if calls != 1 {
			t.Fatal("invalid configuration sent private text")
		}
	}
}
