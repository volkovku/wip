// Package dashboard serves the browser interface on the RPC listener.
package dashboard

import (
	"database/sql"
	"net/http"
	"strings"
	"sync"

	"github.com/volkovku/wip/internal/password"
	"github.com/volkovku/wip/internal/server/store"
)

// New loads browser access settings once. The host includes the listener port.
// Closing stopping ends live streams before the HTTP server drains requests.
func New(host string, db *sql.DB, stopping <-chan struct{}) (*Dashboard, error) {
	return NewWithTransport(host, db, stopping, nil)
}

// NewWithTransport allows an isolated provider transport for the dashboard.
func NewWithTransport(host string, db *sql.DB, stopping <-chan struct{}, transport http.RoundTripper) (*Dashboard, error) {
	verifier, err := password.Load()
	if err != nil {
		return nil, err
	}
	return &Dashboard{
		host: host, db: db, password: verifier, stopping: stopping,
		checks: make(chan struct{}, 2), streams: make(map[*subscription]struct{}),
		provider: translationProvider(), transport: transport, translating: make(chan struct{}, 2),
		pending: make(map[store.TranslationKey]*translationJob),
	}, nil
}

type Dashboard struct {
	host          string
	provider      string
	transport     http.RoundTripper
	translating   chan struct{}
	translationMu sync.Mutex
	pending       map[store.TranslationKey]*translationJob
	db            *sql.DB
	password      *password.Verifier
	checks        chan struct{}
	stopping      <-chan struct{}
	mu            sync.Mutex
	streams       map[*subscription]struct{}
}

// ServeHTTP serves dashboard pages, assets and live events. Numbered plans
// and session deletion confirmations accept explicit POST actions.
func (d *Dashboard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	headers := w.Header()
	headers.Set("Cache-Control", "no-store")
	headers.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	headers.Set("X-Content-Type-Options", "nosniff")
	headers.Set("Referrer-Policy", "no-referrer")
	headers.Set("Cross-Origin-Resource-Policy", "same-origin")
	if !d.local(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	plan := strings.HasPrefix(r.URL.Path, "/dashboard/session/") && strings.HasSuffix(r.URL.Path, "/plan")
	deletion := r.URL.Path == "/dashboard/delete" || strings.HasPrefix(r.URL.Path, "/dashboard/session/") && strings.HasSuffix(r.URL.Path, "/delete")
	approval := strings.HasPrefix(r.URL.Path, "/dashboard/session/") && strings.HasSuffix(r.URL.Path, "/plan/approve")
	answers := strings.HasPrefix(r.URL.Path, "/dashboard/session/") && strings.HasSuffix(r.URL.Path, "/plan/answers")
	if r.Method != http.MethodGet && !((plan || deletion || approval || answers) && r.Method == http.MethodPost) {
		headers.Set("Allow", "GET")
		http.Error(w, "GET required", http.StatusMethodNotAllowed)
		return
	}
	if !d.authorized(r) {
		headers.Set("WWW-Authenticate", `Basic realm="wip dashboard", charset="UTF-8"`)
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}
	switch {
	case answers:
		d.answers(w, r)
	case approval:
		d.approve(w, r)
	case r.URL.Path == "/dashboard/delete":
		d.bulkDelete(w, r)
	case deletion:
		d.deleteSession(w, r)
	case plan && r.Method == http.MethodPost:
		d.translate(w, r)
	case plan:
		d.preview(w, r)
	case strings.HasPrefix(r.URL.Path, "/dashboard/session/") && strings.HasSuffix(r.URL.Path, "/stats"):
		d.statistics(w, r)
	case strings.HasPrefix(r.URL.Path, "/dashboard/session/") && strings.HasSuffix(r.URL.Path, "/activity"):
		d.activity(w, r)
	case strings.HasPrefix(r.URL.Path, "/dashboard/session/"):
		d.session(w, r)
	case r.URL.Path == "/":
		redirect(w, r)
	case r.URL.Path == "/dashboard/":
		d.index(w, r)
	case r.URL.Path == "/dashboard/events":
		d.events(w, r)
	case r.URL.Path == "/dashboard/time.js", r.URL.Path == "/dashboard/index.js", r.URL.Path == "/dashboard/style.css", r.URL.Path == "/dashboard/tabler.min.css", r.URL.Path == "/dashboard/translate.js", r.URL.Path == "/dashboard/approval.js", r.URL.Path == "/dashboard/answers.js", r.URL.Path == "/dashboard/duration.js":
		asset(w, r)
	default:
		http.NotFound(w, r)
	}
}

// Notify invalidates the index after a successful workflow commit.
func (d *Dashboard) Notify(sessionID string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for stream := range d.streams {
		if stream.session == "" || stream.session == sessionID {
			select {
			case stream.changed <- struct{}{}:
			default:
			}
		}
	}
}
