package dashboard

import (
	_ "embed"
	"encoding/base64"
	"html/template"
	"net/http"

	"github.com/volkovku/wip/internal/server/store"
)

//go:embed index.html
var indexHTML string

var indexPage = template.Must(template.New("index").Funcs(template.FuncMap{
	"key":   func(id string) string { return base64.RawURLEncoding.EncodeToString([]byte(id)) },
	"stage": sessionStage,
}).Parse(indexHTML))

func (d *Dashboard) index(w http.ResponseWriter, r *http.Request) {
	projects, err := store.DashboardProjects(r.Context(), d.db)
	if err != nil {
		http.Error(w, "Cannot read projects", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// The same-origin deletion form must retain the local Origin header.
	w.Header().Set("Referrer-Policy", "same-origin")
	indexPage.Execute(w, projects)
}
