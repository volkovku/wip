package rpc

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

func dispatch(ctx context.Context, body []byte, endpoint string, sessions SessionMethods, stopping *atomic.Bool) (response, bool, int) {
	started := time.Now()
	reply := response{Version: "2.0", ID: json.RawMessage("null")}
	if !utf8.Valid(body) || !json.Valid(body) {
		reply.Error = &Error{-32700, "Parse error"}
		return reply, false, http.StatusOK
	}
	fields := object(body)
	id := fields["id"]
	var method string
	if !matchesString(fields["jsonrpc"], "2.0") || len(id) == 0 || !strings.ContainsRune(`"-0123456789`, rune(id[0])) ||
		json.Unmarshal(fields["method"], &method) != nil || method == "" {
		reply.Error = &Error{-32600, "Invalid request"}
		return reply, false, http.StatusOK
	}
	reply.ID = id
	params := object(fields["params"])
	switch method {
	case "server.state", "server.stop":
		if params == nil || len(params) != 0 {
			reply.Error = &Error{-32602, "Invalid params"}
			return reply, false, http.StatusOK
		}
		if method == "server.stop" {
			reply.Result = serverStop()
			if !resultFits(id, reply.Result) {
				return reply, false, http.StatusRequestEntityTooLarge
			}
			if !stopping.CompareAndSwap(false, true) {
				return reply, false, http.StatusServiceUnavailable
			}
			return reply, true, http.StatusOK
		}
		reply.Result = serverState(endpoint)
	case "session.status":
		reply.Result, reply.Error = sessionStatus(ctx, params, sessions)
	case "session.start":
		reply.Result, reply.Error = sessionStart(ctx, params, sessions.Start, started, id)
		if reply.Result == nil && reply.Error == nil {
			return reply, false, http.StatusRequestEntityTooLarge
		}
	default:
		reply.Error = &Error{-32601, "Method not found"}
	}
	return reply, false, http.StatusOK
}
