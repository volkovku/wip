package rpc_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestSessionStatusRPC(t *testing.T) {
	const id = "51a935b3-1f24-4832-92e4-712ce2504917"
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{Status: func(_ context.Context, selector string) (rpc.SessionStatus, error) {
		if selector != id {
			return rpc.SessionStatus{}, rpc.ErrSessionNotFound
		}
		return rpc.SessionStatus{SessionID: id, ProjectID: "ader", Goal: "goal", State: "open", Branch: "main", WorkingTree: "/tree", StartedAt: "2026-12-26T12:00:00Z", Issue: rpc.Issue{Kind: "prompt", Value: "goal"}}, nil
	}})
	send := func(params string) string {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, signed(`{"jsonrpc":"2.0","id":"read","method":"session.status","params":`+params+`}`))
		return rec.Body.String()
	}
	for _, params := range []string{`{}`, `{"session_id":"bad"}`, `{"session_id":" "}`, `{"session_id":1}`, `{"session_id":null}`, `{"session_id":"` + id + `","session_id":"` + id + `"}`, `{"session_id":"` + id + `","extra":false}`} {
		if got := send(params); !strings.Contains(got, `"code":-32602`) {
			t.Errorf("%s: %s", params, got)
		}
	}
	if got := send(`{"session_id":"a34aaf27-6877-4e16-ad37-ba859949e135"}`); !strings.Contains(got, `"code":-32001`) {
		t.Errorf("unknown: %s", got)
	}
	if got := send(`{"session_id":"` + strings.ToUpper(id) + `"}`); got != `{"jsonrpc":"2.0","id":"read","result":{"session_id":"`+id+`","project_id":"ader","goal":"goal","state":"open","branch":"main","working_tree":"/tree","started_at":"2026-12-26T12:00:00Z","finished_at":null,"issue":{"kind":"prompt","value":"goal"}}}`+"\n" {
		t.Errorf("status: %s", got)
	}
}

func TestSessionStatusClientMetadata(t *testing.T) {
	const id = "51a935b3-1f24-4832-92e4-712ce2504917"
	const base = `{"session_id":"` + id + `","project_id":" ader ","goal":"goal","state":"open","branch":" main ","working_tree":" /tree ","started_at":"2026-12-26T12:00:00Z","finished_at":null,"issue":{"kind":"prompt","value":"\n goal \nmore"}}`
	query := func(result string) (rpc.SessionStatus, error) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request struct{ ID json.RawMessage }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"jsonrpc":"2.0","id":` + string(request.ID) + `,"result":` + result + `}`))
		}))
		defer server.Close()
		return rpc.GetSessionStatus(t.Context(), server.URL+"/rpc", credential, id)
	}
	for _, value := range []string{`" ader "`, `" main "`, `" /tree "`} {
		if _, err := query(strings.Replace(base, value, `" \t "`, 1)); !errors.Is(err, rpc.ErrProtocol) {
			t.Errorf("blank %s: %v", value, err)
		}
	}
	if _, err := query(strings.Replace(base, `"goal":"goal"`, `"goal":"unrelated"`, 1)); !errors.Is(err, rpc.ErrProtocol) {
		t.Errorf("unrelated goal: %v", err)
	}
	line := strings.Repeat("界", 120)
	for _, result := range []string{base, strings.Replace(strings.Replace(base, `"goal":"goal"`, `"goal":"`+line+`…"`, 1), ` goal `, ` `+line+`tail `, 1)} {
		got, err := query(result)
		if err != nil || got.ProjectID != " ader " || got.Branch != " main " || got.WorkingTree != " /tree " {
			t.Errorf("valid metadata: %+v, %v", got, err)
		}
	}
}
