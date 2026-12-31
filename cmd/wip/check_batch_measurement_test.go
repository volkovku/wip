package main_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

type reportingMeter struct {
	sync.Mutex
	traffic reportingTraffic
}
type reportingTraffic struct {
	calls                     int
	requests, responses, lost int64
}

func (traffic *reportingTraffic) record(w http.ResponseWriter, r *http.Request, handler http.Handler) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "read failed", http.StatusBadRequest)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	var request struct{ Method string }
	if err := json.Unmarshal(body, &request); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if request.Method == "server.state" {
		handler.ServeHTTP(w, r)
		return
	}
	reply := httptest.NewRecorder()
	handler.ServeHTTP(reply, r)
	traffic.calls++
	traffic.requests += r.ContentLength
	traffic.responses += int64(reply.Body.Len())
	if int64(traffic.calls) == traffic.lost {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(reply.Code)
	w.Write(reply.Body.Bytes())
}

func reportingSession(t *testing.T) (editorCLI, *reportingMeter) {
	t.Helper()
	home, binary, scope := testFixture(t)
	db, err := store.OpenIn(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	const key = "test-key"
	meter := &reportingMeter{}

	var handler http.Handler
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		meter.Lock()
		defer meter.Unlock()
		meter.traffic.record(w, r, handler)
	}))
	t.Cleanup(server.Close)
	handler = rpc.Handler(server.URL+"/rpc", key, func() {}, rpc.SessionMethods{
		Start: store.StartSession(db), ImportPlan: store.ImportPlan(db, time.Now), ApprovePlan: store.ApprovePlan(db, time.Now),
		CompleteTask: store.CompleteTask(db, time.Now), SetCheckpoint: store.SetCheckpoint(db, time.Now), ShowCheckpoint: store.ShowCheckpoint(db),
		PatchCheckpoint: store.PatchCheckpoint(db, time.Now), RecordCheck: store.RecordCheck(db, time.Now), RecordCheckBatch: store.RecordCheckBatch(db, time.Now),
		TrackQuery: store.TrackQuery(db, time.Now), History: store.History(db), Context: store.SessionContext(db), ContextView: store.SessionContextView(db),
	})
	registerTestOwner(t, home, scope, server.URL, key)
	commandFor := func(args ...string) *exec.Cmd { return command(t, binary, home, home+"/data", args...) }
	id := strings.TrimSpace(output(t, commandFor("session-start", "--project-id", "editor", "--issue", "goal", "--branch", "demo", "--working-tree", "/missing")))
	c := editorCLI{t, commandFor, id}
	plan := c.cmd("plan-import", "--stdin", "--session-id", id)
	plan.Stdin = strings.NewReader("# Goal\n## Checks\n- Build\n- Race\n- Docs\n## Task 1 One")
	output(t, plan)
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	return c, meter
}

func TestCheckBatchMeasurements(t *testing.T) {
	for _, lost := range []bool{false, true} {
		var expected []rpc.CheckReport
		for _, batched := range []bool{false, true} {
			c, meter := reportingSession(t)
			event := c.saveSnapshot(0, "A")
			previous := len(c.namedHistory("--commands").Commands.Rows) + 1
			meter.Lock()
			meter.traffic = reportingTraffic{}
			if lost {
				meter.traffic.lost = 5
				if batched {
					meter.traffic.lost = 2
				}
			}
			meter.Unlock()
			if batched {
				c.patch(event, `"next_action":"Run checks"`, true)
			} else {
				var cp rpc.CheckpointResult
				if err := json.Unmarshal([]byte(c.run("checkpoint-show", "--json")), &cp); err != nil || cp.EventID != event {
					t.Fatal(err, cp)
				}
				cp.Report.IfEventID = event
				cp.Report.NextAction = "Run checks"
				raw, err := json.Marshal(cp.Report)
				if err != nil {
					t.Fatal(err)
				}
				c.run("checkpoint-set", string(raw), "--json")
			}
			race := strings.Replace(batchPass, "Build", "Race", 1)
			docs := strings.Replace(batchPass, "Build", "Docs", 1)
			document := batchDocument("measure", strings.Join([]string{batchPass, race, docs}, ","))
			if batched {
				if lost {
					failure(t, c.batchCommand(document, "--json"), "EOF")
				}
				c.batch(document)
			} else {
				for _, report := range []string{batchPass, race, docs} {
					raw := strings.TrimSuffix(report, "}") + `,"revision":1,"source_revision":"base","source_digest":"A"}`
					if lost && report == docs {
						c.reject("EOF", "session-verify", raw, "--json")
						if got := c.view("verify"); got.Checks.Pending != 0 || got.View.Verify.Session[2].Name != "Docs" || got.View.Verify.Session[2].Outcome != "passed" {
							t.Fatal(got)
						}
					} else {
						c.run("session-verify", raw, "--json")
					}
				}
			}
			meter.Lock()
			measured := meter.traffic
			meter.Unlock()
			calls := c.namedHistory("--commands").Commands.Rows[previous:]
			var elapsed int64
			for _, call := range calls {
				if call.DurationMS == nil || call.Outcome != "succeeded" {
					t.Fatal(call)
				}
				elapsed += *call.DurationMS
			}
			want := 5
			if batched {
				want = 2
			}
			recovery := 0
			if lost {
				recovery = 1
			}
			if len(calls) != want+recovery || measured.calls != len(calls) || measured.requests == 0 || measured.responses == 0 {
				t.Fatal(measured, calls)
			}
			t.Logf("batch=%t lost=%t calls=%d request_bytes=%d response_bytes=%d server_ms=%d recovery_calls=%d", batched, lost, measured.calls, measured.requests, measured.responses, elapsed, recovery)
			var actual []rpc.CheckReport
			for _, event := range c.namedHistory().Events {
				if event.CheckReport != nil {
					actual = append(actual, *event.CheckReport)
				}
			}
			if len(actual) != 3 || c.context().Action != "review" {
				t.Fatal(actual)
			}
			if !batched {
				expected = actual
			} else if !reflect.DeepEqual(expected, actual) {
				t.Fatal("different reports")
			}
		}
	}
}

func TestCheckBatchHelp(t *testing.T) {
	c := newEditor(t, "")
	defer output(t, c.cmd("server-stop"))
	for _, name := range []string{"checkpoint-patch", "check-batch"} {
		help := output(t, c.cmd(name, "--help"))
		for _, part := range []string{"1 MiB", "--session-id", "stdin", "--json"} {
			if !strings.Contains(help, part) {
				t.Fatal(fmt.Sprintf("%s missing %s", name, part))
			}
		}
	}
}
