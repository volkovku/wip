package dashboard

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
	"github.com/volkovku/wip/internal/server/store"
)

func (d *Dashboard) readPlan(w http.ResponseWriter, r *http.Request) (plan.View, bool) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/dashboard/session/"), "/plan")
	query, err := url.ParseQuery(r.URL.RawQuery)
	revision, ok := selector(query, "revision")
	if err != nil || !ok || !validSessionID(id) || (r.Method == http.MethodPost && revision == nil) {
		http.Error(w, "invalid plan selector", http.StatusBadRequest)
		return plan.View{}, false
	}
	view, err := store.ReadPlanView(r.Context(), d.db, rpc.PlanSelector{SessionID: id, Revision: revision})
	if errors.Is(err, rpc.ErrSessionNotFound) {
		missingSession(w)
		return plan.View{}, false
	}
	if errors.Is(err, rpc.ErrPlanNotFound) || errors.Is(err, rpc.ErrRevisionNotFound) {
		http.NotFound(w, r)
		return plan.View{}, false
	}
	if err != nil {
		http.Error(w, "Cannot read plan", http.StatusServiceUnavailable)
		return plan.View{}, false
	}
	view.Provider = d.provider
	return view, true
}

func (d *Dashboard) preview(w http.ResponseWriter, r *http.Request) {
	view, ok := d.readPlan(w, r)
	if !ok {
		return
	}
	html, err := view.HTML(true)
	if err != nil {
		http.Error(w, "Cannot render plan", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(html))
}
