package dashboard

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func (d *Dashboard) preview(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/dashboard/session/"), "/plan")
	query, err := url.ParseQuery(r.URL.RawQuery)
	revision, ok := selector(query, "revision")
	if err != nil || !ok || !validSessionID(id) {
		http.Error(w, "invalid plan selector", http.StatusBadRequest)
		return
	}
	_, _, html, err := store.ReadPlan(d.db)(r.Context(), rpc.PlanSelector{SessionID: id, Revision: revision})
	if errors.Is(err, rpc.ErrSessionNotFound) || errors.Is(err, rpc.ErrPlanNotFound) || errors.Is(err, rpc.ErrRevisionNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Cannot read plan", http.StatusServiceUnavailable)
		return
	}
	// The CLI preview uses a fixed inline stylesheet and escaped text.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(html))
}
