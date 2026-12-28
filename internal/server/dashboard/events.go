package dashboard

import (
	"net/http"
	"net/url"
	"time"
)

type subscription struct {
	session string
	changed chan struct{}
}

func (d *Dashboard) events(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	id := query.Get("session")
	if err != nil || len(query) > 0 && (len(query) != 1 || len(query["session"]) != 1 || !validSessionID(id)) {
		http.Error(w, "invalid stream selector", http.StatusBadRequest)
		return
	}
	changed, unsubscribe := d.Subscribe(id)
	defer unsubscribe()

	w.Header().Set("Content-Type", "text/event-stream")
	controller := http.NewResponseController(w)
	message := "data: refresh\n\n"
	for {
		if controller.SetWriteDeadline(time.Now().Add(5*time.Second)) != nil {
			return
		}
		if _, err := w.Write([]byte(message)); err != nil || controller.Flush() != nil {
			return
		}
		select {
		case <-d.stopping:
			return
		case <-r.Context().Done():
			return
		case <-changed:
			message = "data: refresh\n\n"
		case <-time.After(3 * time.Second):
			message = ": keepalive\n\n"
		}
	}
}

// Subscribe shares the post-commit notifications used by SSE and plan.wait.
func (d *Dashboard) Subscribe(id string) (<-chan struct{}, func()) {
	stream := &subscription{id, make(chan struct{}, 1)}
	d.mu.Lock()
	d.streams[stream] = struct{}{}
	d.mu.Unlock()
	return stream.changed, func() {
		d.mu.Lock()
		delete(d.streams, stream)
		d.mu.Unlock()
	}
}
