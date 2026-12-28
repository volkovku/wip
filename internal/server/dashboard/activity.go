package dashboard

import (
	_ "embed"
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"github.com/volkovku/wip/internal/server/store"
)

//go:embed activity.html
var activityHTML string

var activityPage = template.Must(template.Must(sessionPage.Clone()).Parse(activityHTML))

func (d *Dashboard) activity(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/dashboard/session/"), "/activity")
	task, tab, page, ok := activityQuery(r.URL.RawQuery)
	if !ok || !validSessionID(id) {
		http.Error(w, "invalid activity request", http.StatusBadRequest)
		return
	}
	view, err := store.ReadSessionPage(r.Context(), d.db, id, task, tab, page)
	renderSession(w, activityPage, view, true, err)
}

func activityQuery(raw string) (*int64, string, store.HistoryPage, bool) {
	query, err := url.ParseQuery(raw)
	tab := query.Get("view")
	if (tab == "commands" || tab == "steps") && len(query["view"]) == 1 {
		query.Del("view")
	}
	page, validPage := historyPage(query)
	task, ok := selector(query, "task")
	return task, tab, page, err == nil && validPage && ok
}
