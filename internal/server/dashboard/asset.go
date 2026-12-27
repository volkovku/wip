package dashboard

import (
	"embed"
	"net/http"
)

//go:embed index.js style.css
var assets embed.FS

func asset(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, assets, r.URL.Path[len("/dashboard/"):])
}
