package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"
)

// POST /dashboard/session/{id}/plan?revision={number} accepts an empty body
// and X-Wip-Translate: ru. X-Wip-Decision identifies the displayed decision.
// A stale decision returns 409. Success returns the preview as a JSON string.
// Translation is atomic. An unavailable or incomplete result returns 502.
func (d *Dashboard) translate(w http.ResponseWriter, r *http.Request) {
	if !slices.Equal(r.Header.Values("Origin"), []string{"http://" + d.host}) ||
		(!slices.Equal(r.Header.Values("X-Wip-Translate"), []string{"ru"}) && (d.provider != localProvider || !slices.Equal(r.Header.Values("X-Wip-Translate"), []string{"en"}))) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		http.Error(w, "empty body required", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	go func() {
		select {
		case <-ctx.Done():
		case <-d.stopping:
			cancel()
		}
	}()
	deadline, _ := ctx.Deadline()
	err := http.NewResponseController(w).SetWriteDeadline(deadline.Add(5 * time.Second))
	if err != nil && !errors.Is(err, http.ErrNotSupported) {
		http.Error(w, "Translation unavailable", http.StatusServiceUnavailable)
		return
	}
	view, ok := d.readPlan(w, r.WithContext(ctx))
	if !ok {
		return
	}
	tag := view.TranslationTag()
	if !slices.Equal(r.Header.Values("X-Wip-Decision"), []string{tag}) {
		http.Error(w, "Plan decision or provider changed. Refresh the preview before translating.", http.StatusConflict)
		return
	}
	if err := d.translatePlan(ctx, &view, r.Header.Get("X-Wip-Translate")); err != nil {
		reportTranslationFailure(ctx, err)
		if errors.Is(err, errTranslationBusy) {
			http.Error(w, "Translation busy. Try again.", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, "Translation unavailable", http.StatusBadGateway)
		return
	}
	// A decision may change while a translator is running. Never display
	// a result whose preview is no longer current.
	current, ok := d.readPlan(w, r.WithContext(ctx))
	if !ok {
		return
	}
	if current.TranslationTag() != tag {
		http.Error(w, "Plan decision changed. Refresh the preview before translating.", http.StatusConflict)
		return
	}
	// Claims and completion may change while translating unchanged prose.
	view.Progress = current.Progress
	view.Russian = r.Header.Get("X-Wip-Translate") == "ru"
	text, err := view.HTML(false)
	if err != nil {
		http.Error(w, "Cannot render plan", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(text)
}
