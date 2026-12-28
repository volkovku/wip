package dashboard

import (
	"net/url"
	"slices"
	"strconv"

	"github.com/volkovku/wip/internal/server/store"
)

var pageSizes = []int{20, 50, 100, 250, 500}

func historyPage(query url.Values) (store.HistoryPage, bool) {
	page := store.HistoryPage{Size: 50}
	if query.Has("size") {
		size, err := strconv.Atoi(query.Get("size"))
		if err != nil || len(query["size"]) != 1 || strconv.Itoa(size) != query.Get("size") || !slices.Contains(pageSizes, size) {
			return page, false
		}
		page.Size = size
		query.Del("size")
	}
	// At most one position selector. The task selector rejects leftover keys.
	for name, dest := range map[string]*int64{"page": &page.Number, "older": &page.Older, "newer": &page.Newer, "at": &page.At} {
		if query.Has(name) {
			n, err := strconv.ParseInt(query.Get(name), 10, 64)
			if err != nil || n <= 0 || len(query[name]) != 1 || strconv.FormatInt(n, 10) != query.Get(name) {
				return page, false
			}
			*dest = n
			query.Del(name)
			break
		}
	}
	return page, true
}
