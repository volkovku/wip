package rpc_test

import (
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func TestPlanShowSelectors(t *testing.T) {
	handler, _ := stepServer(t, time.Now)
	const selector = `{"session_id":"` + stepSession + `"`
	for _, tc := range []struct {
		params string
		code   int
	}{
		{`{}`, rpc.CodeInvalidParams},
		{`{"session_id":"invalid"}`, rpc.CodeInvalidParams},
		{selector + `,"unknown":1}`, rpc.CodeInvalidParams},
		{selector + `}`, rpc.CodePlanNotFound},
		{selector + `,"revision":1}`, rpc.CodeRevisionNotFound},
	} {
		if got := sendStep(handler, "plan.show", tc.params).Body.String(); !hasErrorCode(got, tc.code) {
			t.Fatalf("%s: %s", tc.params, got)
		}
	}
}
