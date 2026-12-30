package rpc_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestSessionContextVerifyNamedCompatibility(t *testing.T) {
	writes, db := stepServer(t, time.Now)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{ContextView: store.SessionContextView(db)})
	sendStep(writes, "plan.import", planThree)
	sendStep(writes, "plan.approve", decisionOne)
	sendStep(writes, "step.start", strings.TrimSuffix(querySession, "}")+`,"name":"Build"}`)
	params := strings.TrimSuffix(querySession, "}") + `,"view":"verify"}`
	legacy := sendStep(handler, "session.context", params).Body.String()
	if strings.Contains(legacy, "named_steps") || !strings.Contains(legacy, `"verify"`) || strings.Contains(timedRead(handler, "session.context", params), "named_steps") {
		t.Fatal(legacy)
	}
	for _, old := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Wip-Named-Steps") != "1" {
				t.Error("missing independent capability")
			}
			if old {
				r.Header.Del("Wip-Named-Steps")
			}
			r.Host = "127.0.0.1:1234"
			handler.ServeHTTP(w, r)
		}))
		got, err := rpc.GetSessionContextView(t.Context(), server.URL+"/rpc", credential, stepSession, nil, "verify")
		server.Close()
		if err != nil || got.View.Verify == nil || (got.View.Verify.NamedSteps == nil) != old {
			t.Fatal(got, err)
		}
		if !old && len(got.View.Verify.NamedSteps.Open) != 1 {
			t.Fatal(got.View.Verify)
		}
	}
}

func TestSessionContextVerifyNamedProtocol(t *testing.T) {
	writes, db := stepServer(t, time.Now)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{ContextView: store.SessionContextView(db)})
	sendStep(writes, "plan.import", planThree)
	sendStep(writes, "plan.approve", decisionOne)
	params := strings.TrimSuffix(querySession, "}") + `,"view":"verify"}`
	var body struct{ Result map[string]any }
	if err := json.Unmarshal(sendStep(handler, "session.context", params).Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	view := body.Result["view"].(map[string]any)
	verify := view["verify"].(map[string]any)
	read := func() error {
		t.Helper()
		raw, err := json.Marshal(body.Result)
		if err != nil {
			t.Fatal(err)
		}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request struct{ ID json.RawMessage }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":%s}`, request.ID, raw)
		}))
		defer server.Close()
		_, err = rpc.GetSessionContextView(t.Context(), server.URL, credential, stepSession, nil, "verify")
		return err
	}
	const open = `{"step_id":2,"name":"Build","task_id":null,"state":"open"}`
	const recent = `{"step_id":1,"name":"Build","task_id":3,"state":"finished","outcome":"failed"}`
	const both = `{"open":[` + open + `],"recent":[` + recent + `]}`
	verify["named_steps"] = json.RawMessage(both)
	if err := read(); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{
		`null`, `{}`, `{"open":[]}`, `{"recent":[]}`, `{"open":null,"recent":[]}`, `{"open":[],"recent":null}`,
		`{"open":[null],"recent":[]}`, `{"open":[` + open + `,` + open + `],"recent":[]}`,
		`{"open":[` + strings.Replace(open, "2", "1", 1) + `,` + open + `],"recent":[]}`,
		strings.Replace(both, `"step_id":2`, `"step_id":1`, 1),
		strings.Replace(both, `"step_id":2`, `"step_id":0`, 1),
		strings.Replace(both, `"step_id":1`, `"step_id":-1`, 1),
		strings.Replace(both, `"task_id":3`, `"task_id":0`, 1),
		strings.Replace(both, `"task_id":null,`, "", 1),
		strings.Replace(both, `"name":"Build"`, `"name":" "`, 1),
		strings.Replace(both, `"state":"open"`, `"state":"finished"`, 1),
		strings.Replace(both, `"state":"open"`, `"state":"open","outcome":null`, 1),
		strings.Replace(both, `"state":"open"`, `"state":"open","outcome":"failed"`, 1),
		strings.Replace(both, `"state":"finished"`, `"state":"open"`, 1),
		strings.Replace(both, `,"outcome":"failed"`, "", 1),
		strings.Replace(both, `"outcome":"failed"`, `"outcome":"passed"`, 1),
	} {
		verify["named_steps"] = json.RawMessage(invalid)
		if err := read(); err != rpc.ErrProtocol {
			t.Errorf("accepted %s: %v", invalid, err)
		}
	}
	verify["named_steps"] = json.RawMessage(both)
	view["omitted"] = map[string]int{"named_steps.open": 2}
	view["follow_up"] = []string{"wip task-show 3 --session-id " + stepSession + " --json"}
	if err := read(); err != rpc.ErrProtocol {
		t.Error("accepted omissions without session history", err)
	}
	view["follow_up"] = []string{"wip session-history --session-id " + stepSession + " --json"}
	if err := read(); err != nil {
		t.Fatal(err)
	}
	delete(verify, "named_steps")
	if err := read(); err != rpc.ErrProtocol {
		t.Error("accepted an omission without named steps", err)
	}
}
