package rpc

import (
	"bytes"
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

func Handler(endpoint, credential string, stop func(), sessions SessionMethods) http.Handler {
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
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "RPC request exceeds 8 MiB", http.StatusRequestEntityTooLarge)
			return
		}
		if err != nil || !hmac.Equal([]byte(r.Header.Get("Authorization")), []byte(authorization(credential, body))) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		// Admit authenticated requests before dispatch. HTTP shutdown drains admitted handlers.
		if stopping.Load() {
			http.Error(w, "server shutting down", http.StatusServiceUnavailable)
			return
		}
		// Scope the deadline exception to authenticated plan waits only.
		methods := sessions
		if wait := sessions.WaitPlan; wait != nil {
			methods.WaitPlan = func(ctx context.Context, selector PlanSelector) (PlanWaitResult, error) {
				controller := http.NewResponseController(w)
				if err := controller.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
					return PlanWaitResult{}, err
				}
				result, err := wait(ctx, selector)
				controller.SetWriteDeadline(time.Now().Add(5 * time.Second))
				return result, err
			}
		}
		ctx := r.Context()
		if r.Header.Get(workTimeHeader) == "1" {
			ctx = context.WithValue(ctx, workTimeKey{}, true)
		}
		if r.Header.Get(namedStepsHeader) == "1" {
			ctx = context.WithValue(ctx, namedStepsKey{}, true)
		}
		reply, shutdown, status := dispatch(ctx, body, endpoint, methods, &stopping)
		if status == http.StatusRequestEntityTooLarge {
			http.Error(w, "RPC response exceeds 8 MiB", status)
			return
		}
		if status == http.StatusServiceUnavailable {
			http.Error(w, "server shutting down", http.StatusServiceUnavailable)
			return
		}
		if shutdown {
			defer stop()
		}
		var bodyOut bytes.Buffer
		enc := wireEncoder(&bodyOut)
		limit := maxBodyBytes
		if reply.status && reply.Result != nil {
			limit = maxStatusBytes + workflowAllowance + workAllowance
		}
		if err := enc.Encode(reply); err != nil || bodyOut.Len() > limit || reply.status && reply.Result != nil && !statusSizeFits(bodyOut.Len(), reply.Result) {
			http.Error(w, "RPC response exceeds 8 MiB", http.StatusRequestEntityTooLarge)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(bodyOut.Bytes())
	})
}

func wireEncoder(w io.Writer) *json.Encoder {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc
}

func errorSize(rejection *Error) int {
	var data bytes.Buffer
	// The error contains only a code and a message. The envelope owns the newline.
	_ = wireEncoder(&data).Encode(rejection)
	return data.Len() - 1
}

// ResultFits checks the encoded envelope. The encoder preserves raw IDs and appends one newline. Both fragments are already JSON encoded.
func ResultFits(id, result json.RawMessage) bool {
	return resultSize(id, result) <= maxBodyBytes
}

func resultSize(id, result json.RawMessage) int {
	const envelope = `{"jsonrpc":"2.0","id":,"result":}` + "\n"
	return len(envelope) + len(id) + len(result)
}

func (reply response) fits() bool {
	if reply.status {
		return statusSizeFits(resultSize(reply.ID, reply.Result), reply.Result)
	}
	return ResultFits(reply.ID, reply.Result)
}
