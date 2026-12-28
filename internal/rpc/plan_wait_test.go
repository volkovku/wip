package rpc_test

import (
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func TestPlanWaitSelectors(t *testing.T) {
	server, _ := stepServer(t, time.Now)
	for _, raw := range []string{`{}`, querySession, `{"revision":1}`, `{"session_id":"` + stepSession + `","revision":0}`, `{"session_id":"` + stepSession + `","revision":1,"actor":"owner"}`} {
		if got := sendStep(server, "plan.wait", raw).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
}
