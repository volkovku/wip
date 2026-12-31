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

//go:embed usage.html
var usageHTML string

var sessionPage = template.Must(template.New("session").Funcs(template.FuncMap{"eventLabel": eventLabel, "stage": overviewStage}).Parse(sessionHTML + usageHTML))

func overviewStage(next rpc.SessionNext, state string) stageBadge {
	approval := ""
	if next.Draft != nil {
		approval = next.Draft.Approval
	} else if next.Approval != nil {
		approval = *next.Approval
	}
	return sessionStage(state, approval, next.Action)
}

type stageBadge struct {
	Label, Color string
}

func (s stageBadge) ShowTime() bool {
	return s.Label == "Active" || s.Label == "Completed"
}

func sessionStage(state, approval, action string) stageBadge {
	switch strings.ToLower(state) {
	case "finished":
		return stageBadge{"Completed", "green"}
	case "paused":
		return stageBadge{"Paused", "yellow"}
	}
	switch approval {
	case "pending":
		switch action {
		case "answer":
			return stageBadge{"Wait answers", "purple"}
		case "revise":
			return stageBadge{"Answers submitted", "blue"}
		}
		return stageBadge{"Wait approve", "orange"}
	case "rejected":
		return stageBadge{"Rejected", "red"}
	case "approved":
		return stageBadge{"Active", "blue"}
	default:
		return stageBadge{"Open", "secondary"}
	}
}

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
	if !validSessionID(id) {
		http.Error(w, "invalid session ID", http.StatusBadRequest)
		return
	}
	if r.URL.RawQuery != "" {
		if _, _, _, ok := activityQuery(r.URL.RawQuery); !ok {
			http.Error(w, "invalid activity query", http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, r.URL.Path+"/activity?"+r.URL.RawQuery, http.StatusFound)
		return
	}
	view, err := store.ReadOverview(r.Context(), d.db, id)
	renderSession(w, sessionPage, view, false, err)
}

func renderSession(w http.ResponseWriter, page *template.Template, view store.Session, activity bool, err error) {
	if errors.Is(err, rpc.ErrSessionNotFound) {
		missingSession(w)
		return
	}
	if err != nil {
		http.Error(w, "Cannot read session", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	page.Execute(w, struct {
		store.Session
		Sizes    []int
		Activity bool
	}{view, pageSizes, activity})
}

func eventLabel(kind string) string {
	name := strings.ReplaceAll(kind, "-", " ")
	if name != "" {
		name = strings.ToUpper(name[:1]) + name[1:]
	}
	return name
}
