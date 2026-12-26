package rpc_test

import (
	"encoding/json"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestRPCErrorCodes(t *testing.T) {
	for _, tc := range []struct {
		name       string
		code, wire int
	}{
		{"CodeParseError", rpc.CodeParseError, -32700},
		{"CodeInvalidRequest", rpc.CodeInvalidRequest, -32600},
		{"CodeMethodNotFound", rpc.CodeMethodNotFound, -32601},
		{"CodeInvalidParams", rpc.CodeInvalidParams, -32602},
		{"CodeInternalError", rpc.CodeInternalError, -32603},
		{"CodeSessionNotFound", rpc.CodeSessionNotFound, -32001},
		{"CodeTaskNotFound", rpc.CodeTaskNotFound, -32002},
		{"CodeStepNotFound", rpc.CodeStepNotFound, -32003},
		{"CodeStepFinished", rpc.CodeStepFinished, -32004},
		{"CodeScopeClosed", rpc.CodeScopeClosed, -32005},
	} {
		if tc.code != tc.wire {
			t.Errorf("%s = %d, want %d", tc.name, tc.code, tc.wire)
		}
	}
}

func hasErrorCode(body string, code int) bool {
	var reply struct{ Error *rpc.Error }
	return json.Unmarshal([]byte(body), &reply) == nil && reply.Error != nil && reply.Error.Code == code
}
