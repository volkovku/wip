package dashboard

import (
	_ "embed"
	"html/template"
	"net/http"
	"regexp"
	"slices"

	"github.com/volkovku/wip/internal/server/store"
)

//go:embed bulk_delete.html
var bulkDeleteHTML string

var bulkDeletePage = template.Must(template.New("bulk-delete").Parse(bulkDeleteHTML))
var confirmationDigest = regexp.MustCompile(`^[a-f0-9]{64}$`)

// Each UUID needs 45 bytes including the field and separator. Reserve 78
// bytes for the confirmation field within the same 64 KiB limit as preview.
const maxDeletionBody = 64 << 10
const maxDeletionSessions = (maxDeletionBody - 78) / 45

func (d *Dashboard) bulkDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	if !slices.Equal(r.Header.Values("Origin"), []string{"http://" + d.host}) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxDeletionBody)
	if r.URL.RawQuery != "" || r.ParseForm() != nil {
		http.Error(w, "Invalid or oversized selection. Return to Projects and select fewer sessions.", http.StatusBadRequest)
		return
	}
	ids := r.PostForm["session"]
	confirmation, confirming := r.PostForm["confirmation"]
	if len(ids) > maxDeletionSessions {
		http.Error(w, "Too many sessions. Return to Projects and select fewer sessions.", http.StatusBadRequest)
		return
	}
	if len(ids) == 0 || len(r.PostForm) > 2 || len(r.PostForm) == 2 && !confirming ||
		confirming && (len(confirmation) != 1 || !confirmationDigest.MatchString(confirmation[0])) {
		http.Error(w, "Select sessions and review the complete list before deleting.", http.StatusBadRequest)
		return
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !validSessionID(id) || seen[id] {
			http.Error(w, "Select each session once using its UUID.", http.StatusBadRequest)
			return
		}
		seen[id] = true
	}
	view, err := store.DeleteSelection(r.Context(), d.db, ids, r.PostForm.Get("confirmation"))
	if err != nil {
		http.Error(w, "Could not delete the selection. Return to Projects and review the sessions again.", http.StatusServiceUnavailable)
		return
	}
	if view.Deleted {
		for _, id := range ids {
			d.Notify(id)
		}
		http.Redirect(w, r, "/dashboard/", http.StatusSeeOther)
		return
	}
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if confirming || view.Confirmation == "" {
		w.WriteHeader(http.StatusConflict)
	}
	bulkDeletePage.Execute(w, struct {
		store.BulkDeletion
		Changed bool
	}{view, confirming})
}
