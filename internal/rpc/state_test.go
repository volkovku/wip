package rpc_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

const endpoint = "http://127.0.0.1:1234/rpc"
const credential = "private-test-key"
const stop = `{"jsonrpc":"2.0","id":9,"method":"server.stop","params":{}}`

func signed(body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, endpoint, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	mac := hmac.New(sha256.New, []byte(credential))
	mac.Write([]byte(body))
	req.Header.Set("Authorization", "Wip "+hex.EncodeToString(mac.Sum(nil)))
	return req
}

func TestHTTPBoundary(t *testing.T) {
	stops := 0
	handler := rpc.Handler(endpoint, credential, func() { stops++ }, rpc.SessionMethods{})
	for _, tc := range []struct {
		name, body string
		modify     func(*http.Request)
		status     int
	}{
		{"root", stop, func(req *http.Request) { req.URL.Path = "/" }, 404},
		{"GET", stop, func(req *http.Request) { req.Method = "GET" }, 400},
		{"host", stop, func(req *http.Request) { req.Host = "other.local" }, 400},
		{"media", stop, func(req *http.Request) { req.Header.Set("Content-Type", "text/plain") }, 400},
		{"origin", stop, func(req *http.Request) { req.Header.Set("Origin", "http://127.0.0.1:1234") }, 403},
		{"fetch", stop, func(req *http.Request) { req.Header.Set("Sec-Fetch-Site", "same-origin") }, 403},
		{"browser mutation", strings.Replace(stop, "server.stop", "session.start", 1), func(req *http.Request) { req.Header.Set("Sec-Fetch-Mode", "cors") }, 403},
		{"wrong key", stop, func(req *http.Request) { req.Header.Set("Authorization", "Wip invalid") }, 401},
		{"missing key", stop, func(req *http.Request) { req.Header.Del("Authorization") }, 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := signed(tc.body)
			tc.modify(req)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.status || rec.Header().Get("Access-Control-Allow-Origin") != "" || strings.Contains(rec.Body.String(), credential) || stops != 0 {
				t.Fatalf("status %d, body %q, stops %d", rec.Code, rec.Body.String(), stops)
			}
		})
	}
}

func TestRequestValidation(t *testing.T) {
	stops := 0
	handler := rpc.Handler(endpoint, credential, func() { stops++ }, rpc.SessionMethods{})
	for _, tc := range []struct {
		body, id string
		code     int
	}{
		{"{", "null", rpc.CodeParseError},
		{stop + " {}", "null", rpc.CodeParseError},
		{"[]", "null", rpc.CodeInvalidRequest},
		{"null", "null", rpc.CodeInvalidRequest},
		{strings.Replace(stop, "2.0", "1.0", 1), "null", rpc.CodeInvalidRequest},
		{strings.Replace(stop, `"id":9,`, "", 1), "null", rpc.CodeInvalidRequest},
		{strings.Replace(stop, `"id":9`, `"id":false`, 1), "null", rpc.CodeInvalidRequest},
		{strings.Replace(stop, `"id":9`, `"id":null`, 1), "null", rpc.CodeInvalidRequest},
		{strings.Replace(stop, `"method":"server.stop"`, `"method":true`, 1), "null", rpc.CodeInvalidRequest},
		{strings.Replace(stop, `"method":"server.stop"`, `"method":"server.state","method":"server.stop"`, 1), "null", rpc.CodeInvalidRequest},
		{strings.Replace(stop, "server.stop", "unknown", 1), "9", rpc.CodeMethodNotFound},
		{strings.Replace(stop, `,"params":{}`, "", 1), "9", rpc.CodeInvalidParams},
		{strings.Replace(stop, "{}", "[]", 1), "9", rpc.CodeInvalidParams},
		{strings.Replace(stop, "{}", "null", 1), "9", rpc.CodeInvalidParams},
		{strings.Replace(stop, "{}", `{"extra":true}`, 1), "9", rpc.CodeInvalidParams},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, signed(tc.body))
		var reply struct {
			Version    string `json:"jsonrpc"`
			ID, Result json.RawMessage
			Error      *rpc.Error
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil || rec.Code != 200 || reply.Version != "2.0" || string(reply.ID) != tc.id || reply.Result != nil || reply.Error == nil || reply.Error.Code != tc.code || reply.Error.Message == "" || stops != 0 {
			t.Errorf("request %q: status %d, body %q, stops %d", tc.body, rec.Code, rec.Body.String(), stops)
		}
	}
	recEscaped := httptest.NewRecorder()
	handler.ServeHTTP(recEscaped, signed(`{"jsonrpc":"\u0032.0","id":"query","method":"server.state","params":{}}`))
	if !strings.Contains(recEscaped.Body.String(), `"result":{"state":"running"`) {
		t.Errorf("escaped version: %q", recEscaped.Body.String())
	}
	for _, id := range []string{`"query"`, "900719925474099312345"} {
		body := `{"jsonrpc":"2.0","id":` + id + `,"method":"server.state","params":{ }}`
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, signed(body))
		want := `{"jsonrpc":"2.0","id":` + id + `,"result":{"state":"running","endpoint":"` + endpoint + `"}}` + "\n"
		if rec.Body.String() != want {
			t.Errorf("state: %q", rec.Body.String())
		}
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, signed(stop))
	if stops != 1 || rec.Body.String() != `{"jsonrpc":"2.0","id":9,"result":{"state":"stopped","endpoint":null}}`+"\n" {
		t.Fatalf("stop: %q, calls %d", rec.Body.String(), stops)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, signed(stop))
	if rec.Code != http.StatusServiceUnavailable || stops != 1 {
		t.Fatalf("second stop: %d, calls %d", rec.Code, stops)
	}
}

func TestClientReplies(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       string
	}{
		{"wrong ID", `{"jsonrpc":"2.0","id":7,"result":{"state":"stopped","endpoint":null}}`, "protocol"},
		{"numeric version", `{"jsonrpc":2.0,"id":%s,"result":{"state":"stopped","endpoint":null}}`, "protocol"},
		{"escaped strings", `{"jsonrpc":"\u0032.0","id":%s,"result":{"state":"stopped","endpoint":null}}`, "success"},
		{"wrong version", `{"jsonrpc":"1.0","id":%s,"result":{"state":"stopped","endpoint":null}}`, "protocol"},
		{"both", `{"jsonrpc":"2.0","id":%s,"result":{"state":"stopped","endpoint":null},"error":{"code":` + strconv.Itoa(rpc.CodeInvalidParams) + `,"message":"invalid"}}`, "protocol"},
		{"neither", `{"jsonrpc":"2.0","id":%s}`, "protocol"},
		{"null result", `{"jsonrpc":"2.0","id":%s,"result":null}`, "protocol"},
		{"missing endpoint", `{"jsonrpc":"2.0","id":%s,"result":{"state":"stopped"}}`, "protocol"},
		{"malformed", "{", "protocol"},
		{"trailing", `{"jsonrpc":"2.0","id":%s,"result":{"state":"stopped","endpoint":null}} {}`, "protocol"},
		{"server error", `{"jsonrpc":"2.0","id":%s,"error":{"code":` + strconv.Itoa(rpc.CodeInvalidParams) + `,"message":"invalid"}}`, "server"},
		{"redirect", "", "transport"},
		{"lost reply", "", "transport"},
		{"success", `{"jsonrpc":"2.0","id":%s,"result":{"state":"stopped","endpoint":null}}`, "success"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var req struct {
					ID     json.RawMessage
					Method string
					Params json.RawMessage
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Method != "server.stop" || string(req.Params) != "{}" || r.Header.Get("Authorization") == "" {
					t.Errorf("invalid client request: %v", err)
				}
				switch tc.name {
				case "redirect":
					http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
				case "lost reply":
					conn, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					conn.Close()
				default:
					w.Header().Set("Content-Type", "application/json")
					id := string(req.ID)
					if tc.name == "escaped strings" {
						id = fmt.Sprintf(`"\u%04x%s`, id[1], id[2:])
					}
					fmt.Fprint(w, strings.Replace(tc.body, "%s", id, 1))
				}
			}))
			defer server.Close()
			err := rpc.Stop(t.Context(), server.URL+"/rpc", credential)
			var rejection *rpc.Error
			got := "transport"
			switch {
			case err == nil:
				got = "success"
			case errors.Is(err, rpc.ErrProtocol):
				got = "protocol"
			case errors.As(err, &rejection) && rejection.Code == rpc.CodeInvalidParams:
				got = "server"
			}
			if got != tc.want || calls.Load() != 1 {
				t.Fatalf("got %s, error %v, calls %d", got, err, calls.Load())
			}
		})
	}
}
