// Package rpc implements the authenticated local JSON-RPC exchange.
package rpc

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
	"unicode/utf8"
	"uuid"
)

type State struct {
	State    string  `json:"state"`
	Endpoint *string `json:"endpoint"`
}

type request struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type response struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  *State          `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return fmt.Sprintf("server rejected RPC request (%d)", e.Code) }

var ErrProtocol = errors.New("invalid RPC response")

// Sign the exact request so a reused port never receives the runtime credential.
func authorization(credential string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(credential))
	mac.Write(body)
	return "Wip " + hex.EncodeToString(mac.Sum(nil))
}

// Inspect member presence separately from decoding so null and missing fields
// remain distinguishable. Duplicate names must never override a prior method.
func object(data []byte) map[string]json.RawMessage {
	if !utf8.Valid(data) || !json.Valid(data) {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, _ := decoder.Token(); token != json.Delim('{') {
		return nil
	}
	fields := make(map[string]json.RawMessage)
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok || fields[name] != nil {
			return nil
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil
		}
		fields[name] = value
	}
	return fields
}

func matchesString(raw json.RawMessage, expected string) bool {
	var value string
	return json.Unmarshal(raw, &value) == nil && value == expected
}

func Query(ctx context.Context, endpoint, credential string) (State, error) {
	state, err := call(ctx, endpoint, credential, "server.state")
	if err == nil && (state.State != "running" || state.Endpoint == nil || *state.Endpoint != endpoint) {
		return State{}, ErrProtocol
	}
	return state, err
}

func Stop(ctx context.Context, endpoint, credential string) error {
	state, err := call(ctx, endpoint, credential, "server.stop")
	if err == nil && (state.State != "stopped" || state.Endpoint != nil) {
		return ErrProtocol
	}
	return err
}

func call(ctx context.Context, endpoint, credential, method string) (State, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	requestID := uuid.New().String()
	id, err := json.Marshal(requestID)
	if err != nil {
		return State{}, err
	}
	body, err := json.Marshal(request{"2.0", id, method, json.RawMessage("{}")})
	if err != nil {
		return State{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return State{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", authorization(credential, body))
	client := http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return State{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return State{}, fmt.Errorf("RPC HTTP status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4097))
	if err != nil {
		return State{}, err
	}
	if len(data) > 4096 || resp.Header.Get("Content-Type") != "application/json" {
		return State{}, ErrProtocol
	}
	fields := object(data)
	if len(fields) != 3 || !matchesString(fields["jsonrpc"], "2.0") || !matchesString(fields["id"], requestID) {
		return State{}, ErrProtocol
	}
	if raw := fields["error"]; raw != nil {
		members := object(raw)
		var rejection Error
		if members["code"] == nil || members["message"] == nil || json.Unmarshal(raw, &rejection) != nil || rejection.Message == "" || string(members["code"]) == "null" {
			return State{}, ErrProtocol
		}
		return State{}, &rejection
	}
	result := object(fields["result"])
	var state State
	if result["state"] == nil || result["endpoint"] == nil || json.Unmarshal(fields["result"], &state) != nil {
		return State{}, ErrProtocol
	}
	return state, nil
}
