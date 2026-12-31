package dashboard

import (
	_ "embed"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

//go:embed statistics.html
var statisticsHTML string

var statisticsPage = template.Must(template.New("statistics").Funcs(template.FuncMap{
	"label":      eventLabel,
	"duration":   rpc.FormatWork,
	"stageLabel": func(key string) string { return eventLabel(strings.ReplaceAll(key, "_", "-")) },
	"eventURL": func(id string, event int64) string {
		return "/dashboard/session/" + id + "/activity?at=" + strconv.FormatInt(event, 10) + "#event-" + strconv.FormatInt(event, 10)
	},
	"remaining": func(total int, groups []rpc.StatsGroup) int { return total - len(groups) },
}).Parse(statisticsHTML + usageHTML))

func (d *Dashboard) statistics(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/dashboard/session/"), "/stats")
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || !validSessionID(id) {
		http.Error(w, "invalid statistics request", http.StatusBadRequest)
		return
	}
	params := rpc.StatsParams{SessionID: id}
	if query.Has("stage") {
		params.Stage = query.Get("stage")
		if len(query["stage"]) != 1 || !slices.Contains(rpc.StatsStages[:], params.Stage) {
			http.Error(w, "invalid statistics stage", http.StatusBadRequest)
			return
		}
		query.Del("stage")
	}
	if query.Has("page") {
		raw := query.Get("page")
		params.Page, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || params.Page <= 0 || len(query["page"]) != 1 || strconv.FormatInt(params.Page, 10) != raw {
			http.Error(w, "invalid statistics page", http.StatusBadRequest)
			return
		}
		query.Del("page")
	}
	if len(query) != 0 {
		http.Error(w, "invalid statistics query", http.StatusBadRequest)
		return
	}
	stats, err := store.SessionStats(d.db, time.Now)(r.Context(), params)
	if errors.Is(err, rpc.ErrSessionNotFound) {
		missingSession(w)
		return
	}
	if err != nil {
		http.Error(w, "Cannot read statistics", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	statisticsPage.Execute(w, stats)
}
