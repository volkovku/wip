package dashboard

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func (d *Dashboard) approve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	tag := r.Header.Values("X-Wip-Approve")
	if !slices.Equal(r.Header.Values("Origin"), []string{"http://" + d.host}) || len(tag) != 1 || tag[0] == "" || len(r.Header.Values("X-Wip-Translate")) != 0 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/dashboard/session/"), "/plan/approve")
	query, err := url.ParseQuery(r.URL.RawQuery)
	revision, ok := selector(query, "revision")
	if err != nil || !ok || revision == nil || !validSessionID(id) || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		http.Error(w, "Invalid plan selector or nonempty request", http.StatusBadRequest)
		return
	}
	params := rpc.PlanDecisionParams{SessionID: id, Revision: *revision, Actor: "dashboard"}
	_, err = store.ApproveDisplayedPlan(d.db, time.Now, tag[0])(r.Context(), params, time.Now(), nil)
	switch {
	case errors.Is(err, rpc.ErrSessionNotFound), errors.Is(err, rpc.ErrPlanNotFound), errors.Is(err, rpc.ErrRevisionNotFound):
		http.NotFound(w, r)
	case errors.Is(err, rpc.ErrStaleRevision), errors.Is(err, rpc.ErrScopeClosed):
		http.Error(w, "The plan or its decision changed. Refresh and review the current revision.", http.StatusConflict)
	case errors.Is(err, rpc.ErrQuestions):
		http.Error(w, rpc.ErrQuestions.Error(), http.StatusUnprocessableEntity)
	case errors.Is(err, rpc.ErrUnmappedCriteria):
		http.Error(w, "Map all criteria before approving this plan.", http.StatusUnprocessableEntity)
	case errors.Is(err, rpc.ErrActiveTask):
		http.Error(w, "Finish open steps on removed tasks before approval.", http.StatusUnprocessableEntity)
	case err != nil:
		http.Error(w, "Approval unavailable. Check the current decision before retrying.", http.StatusServiceUnavailable)
	default:
		d.Notify(id)
		w.WriteHeader(http.StatusNoContent)
	}
}
