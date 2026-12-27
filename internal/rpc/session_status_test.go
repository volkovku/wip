package rpc_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestSessionStatusRPC(t *testing.T) {
	const workflow = `,"workflow":{"revision":null,"approval":null,"stage":"import","completed":0,"total":0,"blocked":0,"reason":"Import a plan","latest_reports":[]}`
	const id = "51a935b3-1f24-4832-92e4-712ce2504917"
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{Status: func(_ context.Context, selector string) (rpc.SessionStatus, error) {
		if selector != id {
			return rpc.SessionStatus{}, rpc.ErrSessionNotFound
		}
		return rpc.SessionStatus{SessionID: id, ProjectID: "ader", Goal: "goal", State: "open", Branch: "main", WorkingTree: "/tree", LastActivityAt: "2026-12-26T12:00:00Z", StartedAt: "2026-12-26T12:00:00Z", Issue: rpc.Issue{Kind: "prompt", Value: "goal"}, Workflow: rpc.Workflow{Stage: "import", Reason: "Import a plan", LatestReports: []rpc.CheckSummary{}}}, nil
	}})
	send := func(params string) string {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, signed(`{"jsonrpc":"2.0","id":"read","method":"session.status","params":`+params+`}`))
		return rec.Body.String()
	}
	for _, params := range []string{`{}`, `{"session_id":"bad"}`, `{"session_id":" "}`, `{"session_id":1}`, `{"session_id":null}`, `{"session_id":"` + id + `","session_id":"` + id + `"}`, `{"session_id":"` + id + `","extra":false}`} {
		if got := send(params); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Errorf("%s: %s", params, got)
		}
	}
	if got := send(`{"session_id":"a34aaf27-6877-4e16-ad37-ba859949e135"}`); !hasErrorCode(got, rpc.CodeSessionNotFound) {
		t.Errorf("unknown: %s", got)
	}
	if got := send(`{"session_id":"` + strings.ToUpper(id) + `"}`); got != `{"jsonrpc":"2.0","id":"read","result":{"last_activity_at":"2026-12-26T12:00:00Z","session_id":"`+id+`","project_id":"ader","goal":"goal","state":"open","branch":"main","working_tree":"/tree","started_at":"2026-12-26T12:00:00Z","finished_at":null,"issue":{"kind":"prompt","value":"goal"}`+workflow+`}}`+"\n" {
		t.Errorf("status: %s", got)
	}
}

func TestSessionStatusClientMetadata(t *testing.T) {
	const workflow = `,"workflow":{"revision":null,"approval":null,"stage":"import","completed":0,"total":0,"blocked":0,"reason":"Import a plan","latest_reports":[]}`
	const id = "51a935b3-1f24-4832-92e4-712ce2504917"
	const base = `{"last_activity_at":"2026-12-26T12:00:00Z","session_id":"` + id + `","project_id":" ader ","goal":"goal","state":"open","branch":" main ","working_tree":" /tree ","started_at":"2026-12-26T12:00:00Z","finished_at":null,"issue":{"kind":"prompt","value":"\n goal \nmore"}` + workflow + `}`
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
	finished := strings.Replace(base, `"state":"open"`, `"state":"finished"`, 1)
	finished = strings.Replace(finished, "import", "finished", 1)
	finished = strings.Replace(finished, `"finished_at":null`, `"finished_at":"2026-12-26T12:00:01Z"`, 1)
	if _, err := query(finished); !errors.Is(err, rpc.ErrProtocol) {
		t.Errorf("activity before finish: %v", err)
	}
	for _, stamp := range []string{"2026-12-26T12:00:01Z", "2026-12-26T12:00:02Z"} {
		got, err := query(strings.Replace(finished, "2026-12-26T12:00:00Z", stamp, 1))
		if err != nil || got.LastActivityAt != stamp {
			t.Errorf("finished activity %s: %+v, %v", stamp, got, err)
		}
	}
	for _, stamp := range []string{`null`, `"2026-12-26T11:59:59Z"`, `"2026-12-26T12:00:00+00:00"`, `"2026-12-26T12:00:00.0000001Z"`} {
		if _, err := query(strings.Replace(base, `"2026-12-26T12:00:00Z"`, stamp, 1)); !errors.Is(err, rpc.ErrProtocol) {
			t.Errorf("activity %s: %v", stamp, err)
		}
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

func TestSessionStatusErrorLimit(t *testing.T) {
	const id = "51a935b3-1f24-4832-92e4-712ce2504917"
	const limit = 8 << 20
	for _, size := range []int{limit, limit + 1} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request struct{ ID json.RawMessage }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
				return
			}
			reply := `{"jsonrpc":"2.0","id":` + string(request.ID) + `,"error":{"code":` + strconv.Itoa(rpc.CodeSessionNotFound) + `,"message":"session not found"}}`
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(reply + strings.Repeat(" ", size-len(reply)-1) + "\n"))
		}))
		_, err := rpc.GetSessionStatus(t.Context(), server.URL+"/rpc", credential, id)
		server.Close()
		var rejection *rpc.Error
		if size == limit && (!errors.As(err, &rejection) || rejection.Code != rpc.CodeSessionNotFound) {
			t.Errorf("fitting error: %v", err)
		}
		if size > limit && !errors.Is(err, rpc.ErrProtocol) {
			t.Errorf("oversized error: %v", err)
		}
	}
}
