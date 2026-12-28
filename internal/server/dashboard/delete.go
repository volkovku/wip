package dashboard

import (
	_ "embed"
	"errors"
	"html/template"
	"net/http"
	"slices"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

//go:embed delete.html
var deleteHTML string

var deletePage = template.Must(template.New("delete").Parse(deleteHTML))

func missingSession(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	w.Write([]byte(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Session unavailable</title>
  <link rel="stylesheet" href="/dashboard/tabler.min.css">
  <link rel="stylesheet" href="/dashboard/style.css">
</head>
<body class="wip-ui">
  <main class="container-fluid page-body">
    <div class="alert alert-info">This session no longer exists. <a href="/dashboard/">Return to projects</a></div>
  </main>
</body>
</html>`))
}

func (d *Dashboard) deleteSession(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/dashboard/session/"), "/delete")
	if !validSessionID(id) || r.URL.RawQuery != "" {
		http.Error(w, "Invalid deletion selector", http.StatusBadRequest)
		return
	}
	var confirmation string
	if r.Method == http.MethodPost {
		if !slices.Equal(r.Header.Values("Origin"), []string{"http://" + d.host}) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 512)
		if r.ParseForm() != nil || len(r.PostForm) != 1 || len(r.PostForm["confirmation"]) != 1 || r.PostForm.Get("confirmation") == "" {
			http.Error(w, "Confirm the selected session before deleting.", http.StatusBadRequest)
			return
		}
		confirmation = r.PostForm.Get("confirmation")
	}
	view, err := store.SessionDeletion(r.Context(), d.db, id, confirmation)
	if errors.Is(err, rpc.ErrSessionNotFound) {
		missingSession(w)
		return
	}
	if err != nil {
		http.Error(w, "Could not delete the session. Refresh its details and try again.", http.StatusServiceUnavailable)
		return
	}
	if view.Deleted {
		d.Notify(id)
		http.Redirect(w, r, "/dashboard/", http.StatusSeeOther)
		return
	}
	// A same-origin form submission must retain the local Origin header.
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if confirmation != "" {
		w.WriteHeader(http.StatusConflict)
	}
	deletePage.Execute(w, struct {
		store.Deletion
		Changed bool
	}{view, confirmation != ""})
}
