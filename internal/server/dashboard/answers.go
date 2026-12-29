package dashboard

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func (d *Dashboard) answers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	tag := r.Header.Values("X-Wip-Answers")
	if !slices.Equal(r.Header.Values("Origin"), []string{"http://" + d.host}) || len(tag) != 1 || tag[0] == "" ||
		!slices.Equal(r.Header.Values("Content-Type"), []string{"application/json"}) ||
		len(r.Header.Values("X-Wip-Approve")) != 0 || len(r.Header.Values("X-Wip-Translate")) != 0 {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/dashboard/session/"), "/plan/answers")
	query, err := url.ParseQuery(r.URL.RawQuery)
	revision, ok := selector(query, "revision")
	if err != nil || !ok || revision == nil || !validSessionID(id) {
		http.Error(w, "Invalid plan selector", http.StatusBadRequest)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, rpc.MaxSubmissionBytes))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		http.Error(w, "Answers exceed 64 KiB", http.StatusRequestEntityTooLarge)
		return
	}
	var input struct {
		Answers []map[string]json.RawMessage `json:"answers"`
	}
	if err != nil || jsonv2.Unmarshal(body, &input, jsonv2.RejectUnknownMembers(true)) != nil || len(input.Answers) == 0 || len(input.Answers) > rpc.MaxQuestions {
		http.Error(w, "Invalid answers", http.StatusBadRequest)
		return
	}
	answers := make([]rpc.Answer, len(input.Answers))
	for i, fields := range input.Answers {
		answer := &answers[i]
		if len(fields) != 2 || jsonv2.Unmarshal(fields["question_id"], &answer.QuestionID) != nil ||
			!parseChoice(fields, answer) {
			http.Error(w, "Invalid answer", http.StatusBadRequest)
			return
		}
	}
	err = store.SubmitAnswers(r.Context(), d.db, id, *revision, tag[0], answers)
	switch {
	case errors.Is(err, rpc.ErrSessionNotFound), errors.Is(err, rpc.ErrPlanNotFound):
		http.NotFound(w, r)
	case errors.Is(err, rpc.ErrStaleRevision), errors.Is(err, rpc.ErrScopeClosed):
		http.Error(w, "This round has changed. Refresh the plan.", http.StatusConflict)
	case errors.Is(err, rpc.ErrInvalidPlan):
		http.Error(w, "Choose one answer per question and complete each Other field.", http.StatusBadRequest)
	case err != nil:
		http.Error(w, "Submission unavailable. Check the current plan before retrying.", http.StatusServiceUnavailable)
	default:
		d.Notify(id)
		w.WriteHeader(http.StatusNoContent)
	}
}

func parseChoice(fields map[string]json.RawMessage, answer *rpc.Answer) bool {
	if raw, ok := fields["option_id"]; ok {
		return jsonv2.Unmarshal(raw, &answer.OptionID) == nil && answer.OptionID > 0
	}
	return jsonv2.Unmarshal(fields["text"], &answer.Text) == nil && answer.Text != ""
}
