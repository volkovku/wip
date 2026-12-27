package dashboard

import (
	_ "embed"
	"html/template"
	"net/http"

	"github.com/volkovku/wip/internal/server/store"
)

//go:embed index.html
var indexHTML string

var indexPage = template.Must(template.New("index").Parse(indexHTML))

func (d *Dashboard) index(w http.ResponseWriter, r *http.Request) {
	projects, err := store.Projects(r.Context(), d.db)
	if err != nil {
		http.Error(w, "Cannot read projects", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	indexPage.Execute(w, projects)
}
