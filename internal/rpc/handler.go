package rpc

import (
	"crypto/hmac"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"unicode/utf8"
)

func Handler(endpoint, credential string, stop func()) http.Handler {
	host := strings.TrimSuffix(strings.TrimPrefix(endpoint, "http://"), "/rpc")
	var stopping atomic.Bool
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rpc" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost || r.Host != host || len(r.Header.Values("Content-Type")) != 1 || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "invalid RPC request", http.StatusBadRequest)
			return
		}
		for header := range r.Header {
			if header == "Origin" || strings.HasPrefix(header, "Sec-Fetch-") {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
		if err != nil || !hmac.Equal([]byte(r.Header.Get("Authorization")), []byte(authorization(credential, body))) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		reply := dispatch(body, endpoint)
		shutdown := reply.Result != nil && reply.Result.State == "stopped"
		if stopping.Load() || (shutdown && !stopping.CompareAndSwap(false, true)) {
			http.Error(w, "server shutting down", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(reply)
		if shutdown {
			stop()
		}
	})
}

func dispatch(body []byte, endpoint string) response {
	reply := response{Version: "2.0", ID: json.RawMessage("null")}
	if !utf8.Valid(body) || !json.Valid(body) {
		reply.Error = &Error{-32700, "Parse error"}
		return reply
	}
	fields := object(body)
	id := fields["id"]
	var method string
	if !matchesString(fields["jsonrpc"], "2.0") || len(id) == 0 || !strings.ContainsRune(`"-0123456789`, rune(id[0])) ||
		json.Unmarshal(fields["method"], &method) != nil || method == "" {
		reply.Error = &Error{-32600, "Invalid request"}
		return reply
	}
	reply.ID = id
	params := object(fields["params"])
	switch {
	case method != "server.state" && method != "server.stop":
		reply.Error = &Error{-32601, "Method not found"}
	case params == nil || len(params) != 0:
		reply.Error = &Error{-32602, "Invalid params"}
	case method == "server.state":
		reply.Result = &State{"running", &endpoint}
	default:
		reply.Result = &State{State: "stopped"}
	}
	return reply
}
