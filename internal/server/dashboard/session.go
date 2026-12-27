package dashboard

import (
	_ "embed"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"uuid"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

//go:embed session.html
var sessionHTML string

var sessionPage = template.Must(template.New("session").Funcs(template.FuncMap{"eventLabel": eventLabel}).Parse(sessionHTML))

func validSessionID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}

func selector(query url.Values, name string) (*int64, bool) {
	if name == "revision" && len(query[name]) == 1 && query.Get(name) == "latest" && len(query) == 1 {
		return nil, true
	}
	if name == "task" && len(query[name]) == 1 && query.Get(name) == "" && len(query) == 1 {
		return nil, true
	}
	if len(query) == 0 {
		return nil, true
	}
	if len(query) != 1 || len(query[name]) != 1 {
		return nil, false
	}
	value, err := strconv.ParseInt(query.Get(name), 10, 64)
	return &value, err == nil && value > 0 && strconv.FormatInt(value, 10) == query.Get(name)
}

func (d *Dashboard) session(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/dashboard/session/")
	query, err := url.ParseQuery(r.URL.RawQuery)
	commands := query.Get("view") == "commands" && len(query["view"]) == 1
	if commands {
		query.Del("view")
	}
	task, ok := selector(query, "task")
	if err != nil || !ok || !validSessionID(id) {
		http.Error(w, "invalid session ID", http.StatusBadRequest)
		return
	}
	view, err := store.ReadSession(r.Context(), d.db, id, task, commands)
	if errors.Is(err, rpc.ErrSessionNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Cannot read session", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	sessionPage.Execute(w, view)
}

func eventLabel(kind string) string {
	name := strings.ReplaceAll(kind, "-", " ")
	if name != "" {
		name = strings.ToUpper(name[:1]) + name[1:]
	}
	return name
}
