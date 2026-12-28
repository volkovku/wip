package rpc_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestSessionExportMalformed(t *testing.T) {
	const id = "51a935b3-1f24-4832-92e4-712ce2504917"
	for _, result := range []string{
		`{"session_id":"` + id + `","project_id":"P"}`,
		`{"session_id":"` + id + `","project_id":"P","agent_reports":true,"branch":"main","working_tree":"/missing","state":"open","plan":null,"tasks":[],"decisions":[],"next":{"session_id":"` + id + `","project_id":"P","revision":null,"approval":null,"goal":"Goal","completed":0,"total":0,"action":"import","actor":"agent","reason":"Import a plan","task_id":null,"summary":null},"checkpoint":null,"current_source":null,"active_corrections":[],"evidence":[{"event_id":1,"revision":1,"current":true,"task_review":{"request_id":1}}]}`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct{ ID json.RawMessage }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"jsonrpc":"2.0","id":` + string(req.ID) + `,"result":` + result + `}`))
		}))
		_, err := rpc.ExportSession(t.Context(), server.URL+"/rpc", credential, id)
		server.Close()
		if err != rpc.ErrProtocol {
			t.Fatalf("expected invalid result, got %v", err)
		}
	}
}
