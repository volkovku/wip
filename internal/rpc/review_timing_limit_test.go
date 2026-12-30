package rpc_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestReviewTimingHandoffLimit(t *testing.T) {
	now := time.UnixMicro(stepEpoch + 123456)
	server, _ := stepServer(t, func() time.Time { return now })
	expectDoneCall(t, server, "plan.import", planThree, `"revision":1`)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approval":"approved"`)
	expectDoneCall(t, server, "task.start", claimThree, `"step_id":1`)
	handoff := func(size int) string {
		report := strings.Replace(reportJSON, "first", strings.Repeat("x", size), 1)
		return sendStep(server, "task.handoff", strings.TrimSuffix(claimThree, "}")+`,"report":`+report+"}").Body.String()
	}
	show := func() string {
		t.Helper()
		request := signed(`{"jsonrpc":"2.0","id":"` + stepSession + `","method":"task.show","params":` + claimThree + "}")
		request.Header.Set("Wip-Work-Time", "1")
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, request)
		if rec.Code != 200 {
			t.Fatal(rec.Code)
		}
		return rec.Body.String()
	}
	if got := handoff(1); !strings.Contains(got, `"version":5`) {
		t.Fatal(got)
	}
	before := show()
	if !strings.Contains(before, `"work":{"elapsed_us":0,"running_since":"2026-01-01T00:00:00.123456Z"}`) {
		t.Fatal(before)
	}
	history := sendStep(server, "session.history", querySession).Body.String()
	// A single-digit version and zero elapsed time can each grow to 19
	// decimal digits. The anchor already has full microsecond precision.
	const growth = 18 + 18
	exact := 1 + (8 << 20) - len(before) - growth
	for _, size := range []int{exact + 1, exact + 64} {
		if got := handoff(size); !hasErrorCode(got, rpc.CodeTaskTooLarge) {
			t.Fatalf("accepted handoff of %d bytes: %s", size, got)
		}
		if show() != before || sendStep(server, "session.history", querySession).Body.String() != history {
			t.Fatal("rejected handoff changed task or history")
		}
	}
	if got := handoff(exact); !strings.Contains(got, `"version":6`) {
		t.Fatal(got)
	}
	after := show()
	if len(after) != (8<<20)-growth || !strings.Contains(after, `"version":6`) {
		t.Fatal(len(after))
	}
}

func TestReviewTimingStatusLimit(t *testing.T) {
	_, db := stepServer(t, time.Now)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		Start: store.StartSession(db), Status: store.SessionStatus(db), StartStep: store.StartStep(db, time.Now),
	})
	const body = `{"jsonrpc":"2.0","id":"` + stepSession + `","result":{"session_id":"` + stepSession + `","project_id":"ader","goal":"goal","state":"open","branch":"","working_tree":"/tree","started_at":"2026-01-01T00:00:00.123456Z","finished_at":null,"issue":{"kind":"prompt","value":"goal"}}}` + "\n"
	branch := strings.Repeat("x", (8<<20)-len(body))
	create := func(value string) *httptest.ResponseRecorder {
		return sendStep(handler, "session.start", `{"project_id":"ader","issue":{"kind":"prompt","value":"goal"},"branch":"`+value+`","working_tree":"/tree"}`)
	}
	if reply := create(branch + "x"); !hasErrorCode(reply.Body.String(), rpc.CodeInvalidParams) {
		t.Fatalf("oversized session accepted: %d", reply.Code)
	}
	rec := create(branch)
	var response struct{ Result rpc.StartResult }
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || response.Result.SessionID == "" {
		t.Fatal(rec.Code, err)
	}
	id := response.Result.SessionID
	params := `{"session_id":"` + id + `"}`
	client := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = strings.TrimSuffix(strings.TrimPrefix(endpoint, "http://"), "/rpc")
		handler.ServeHTTP(w, r)
	}))
	defer client.Close()
	check := func(active bool) {
		t.Helper()
		request := signed(`{"jsonrpc":"2.0","method":"session.status","id":"` + stepSession + `","params":` + params + `}`)
		legacy := httptest.NewRecorder()
		handler.ServeHTTP(legacy, request)
		if legacy.Code != 200 || strings.Contains(legacy.Body.String(), `"work":`) {
			t.Fatalf("legacy response: %d, bytes %d", legacy.Code, legacy.Body.Len())
		}
		if err := checkReviewStatus(t.Context(), client.URL+"/rpc", id, branch, active); err != nil {
			t.Fatal(err)
		}
	}
	check(false)
	expectDoneCall(t, handler, "step.start", strings.TrimSuffix(params, "}")+`,"name":"work"}`, `"step_id":`)
	check(true)
}

func checkReviewStatus(ctx context.Context, url, id, branch string, active bool) error {
	position := "before step"
	if active {
		position = "after step"
	}
	var received atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotFirstResponseByte: func() { received.Store(true) },
	})
	start := time.Now()
	status, err := rpc.GetSessionStatus(ctx, url, credential, id)
	if err == nil && status.Branch == branch && (status.Work != nil) == active && (!active || status.Work.RunningSince != "") {
		return nil
	}
	phase := "await response"
	if received.Load() {
		phase = "response"
	}
	class := "transport"
	var rejection *rpc.Error
	switch {
	case err == nil:
		class = "timing mismatch"
	case errors.Is(err, context.DeadlineExceeded):
		class = "deadline"
	case errors.Is(err, context.Canceled):
		class = "canceled"
	case errors.Is(err, rpc.ErrProtocol):
		class = "protocol"
	case errors.As(err, &rejection):
		class = "RPC rejection"
	// call returns plain errors for these HTTP responses. Match only its fixed
	// text and keep error details out of the diagnostic.
	case err.Error() == "RPC response exceeds 8 MiB":
		class = "response size"
	case strings.HasPrefix(err.Error(), "RPC HTTP status "):
		class = "HTTP rejection"
	}
	return fmt.Errorf("session.status %s phase=%s class=%s elapsed=%s", position, phase, class, time.Since(start))
}

func TestReviewTimingStatusDiagnostics(t *testing.T) {
	ctx, cancel := context.WithDeadline(t.Context(), time.Unix(0, 0))
	defer cancel()
	for _, test := range []struct {
		ctx    context.Context
		active bool
		status int
		want   string
	}{
		{ctx, false, http.StatusOK, "session.status before step phase=await response class=deadline elapsed="},
		{t.Context(), true, http.StatusOK, "session.status after step phase=response class=protocol elapsed="},
		{t.Context(), true, http.StatusRequestEntityTooLarge, "session.status after step phase=response class=response size elapsed="},
		{t.Context(), true, http.StatusServiceUnavailable, "session.status after step phase=response class=HTTP rejection elapsed="},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(test.status)
			w.Write([]byte("private response"))
		}))
		defer server.Close()
		err := checkReviewStatus(test.ctx, server.URL+"/rpc", stepSession, "private branch", test.active)
		if err == nil || !strings.HasPrefix(err.Error(), test.want) || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), server.URL) {
			t.Errorf("HTTP %d: unexpected status diagnostic %q", test.status, err)
		}
	}
}
