// Package dashboard serves the read-only browser interface on the RPC listener.
package dashboard

import (
	"database/sql"
	"net/http"
	"strings"
	"sync"

	"github.com/volkovku/wip/internal/password"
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
		transport: transport, translating: make(chan struct{}, 2),
	}, nil
}

type Dashboard struct {
	host        string
	transport   http.RoundTripper
	translating chan struct{}
	db          *sql.DB
	password    *password.Verifier
	checks      chan struct{}
	stopping    <-chan struct{}
	mu          sync.Mutex
	streams     map[*subscription]struct{}
}

// ServeHTTP serves dashboard pages, assets and live events. Only a numbered
// plan preview accepts POST, for an explicit translation request.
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
	if r.Method != http.MethodGet && !(plan && r.Method == http.MethodPost) {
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
	case plan && r.Method == http.MethodPost:
		d.translate(w, r)
	case plan:
		d.preview(w, r)
	case strings.HasPrefix(r.URL.Path, "/dashboard/session/"):
		d.session(w, r)
	case r.URL.Path == "/":
		redirect(w, r)
	case r.URL.Path == "/dashboard/":
		d.index(w, r)
	case r.URL.Path == "/dashboard/events":
		d.events(w, r)
	case r.URL.Path == "/dashboard/index.js", r.URL.Path == "/dashboard/style.css", r.URL.Path == "/dashboard/translate.js":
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
