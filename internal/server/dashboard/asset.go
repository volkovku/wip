package dashboard

import (
	"embed"
	"net/http"
)

//go:embed index.js time.js style.css tabler.min.css Tabler-LICENSE translate.js approval.js answers.js duration.js
var assets embed.FS

func asset(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, assets, r.URL.Path[len("/dashboard/"):])
}
