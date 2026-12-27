package dashboard

import "net/http"

func (d *Dashboard) local(r *http.Request) bool {
	if r.Host != d.host {
		return false
	}
	for _, origin := range r.Header.Values("Origin") {
		if origin != "http://"+d.host {
			return false
		}
	}
	for _, site := range r.Header.Values("Sec-Fetch-Site") {
		if site != "none" && site != "same-origin" {
			return false
		}
	}
	for _, dest := range r.Header.Values("Sec-Fetch-Dest") {
		if dest == "frame" || dest == "iframe" || dest == "embed" || dest == "object" {
			return false
		}
	}
	return true
}

func (d *Dashboard) authorized(r *http.Request) bool {
	if d.password == nil {
		return true
	}
	user, password, ok := r.BasicAuth()
	if !ok || user != "wip" || r.Context().Err() != nil {
		return false
	}
	select {
	case <-r.Context().Done():
		return false
	case d.checks <- struct{}{}:
	}
	defer func() { <-d.checks }()
	return r.Context().Err() == nil && d.password.Matches(password)
}
