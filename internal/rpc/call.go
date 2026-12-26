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

const (
	maxBodyBytes      = 8 << 20
	maxLifecycleBytes = 4 << 10

	// A comma, field name and the longest UTC timestamp at microsecond precision.
	activityAllowance = len(`,"last_activity_at":"2026-01-01T00:00:00.123456Z"`)
	maxStatusBytes    = maxBodyBytes + activityAllowance
)

type request struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  any             `json:"params"`
}

type response struct {
	status  bool
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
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

func call(ctx context.Context, endpoint, credential, method string, params any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	requestID := uuid.New().String()
	id, err := json.Marshal(requestID)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(request{"2.0", id, method, params})
	if err != nil {
		return nil, err
	}
	if len(body) > maxBodyBytes {
		return nil, errors.New("RPC request exceeds 8 MiB")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", authorization(credential, body))
	client := http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("RPC HTTP status %d", resp.StatusCode)
	}
	limit := maxBodyBytes
	if method == "session.status" {
		limit = maxStatusBytes
	}
	if method == "server.state" || method == "server.stop" {
		limit = maxLifecycleBytes
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit+1)))
	if err != nil {
		return nil, err
	}
	if len(data) > limit || resp.Header.Get("Content-Type") != "application/json" {
		return nil, ErrProtocol
	}
	fields := object(data)
	if len(fields) != 3 || !matchesString(fields["jsonrpc"], "2.0") || !matchesString(fields["id"], requestID) {
		return nil, ErrProtocol
	}
	if raw := fields["error"]; raw != nil {
		if len(data) > maxBodyBytes {
			return nil, ErrProtocol
		}
		members := object(raw)
		var rejection Error
		if len(members) != 2 || members["code"] == nil || members["message"] == nil ||
			json.Unmarshal(raw, &rejection) != nil || rejection.Message == "" || string(members["code"]) == "null" {
			return nil, ErrProtocol
		}
		return nil, &rejection
	}
	if fields["result"] == nil {
		return nil, ErrProtocol
	}
	return fields["result"], nil
}
