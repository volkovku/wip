package rpc_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

const decisionOne = `{"session_id":"` + stepSession + `","revision":1}`
const rejectOne = `{"session_id":"` + stepSession + `","revision":1,"reason":"Specify which occurrence stays selected.","actor":"reviewer"}`

func TestPlanDecisions(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer server.Close()
	now := func() time.Time { return time.UnixMicro(stepEpoch + 9) }
	dataHome := t.TempDir()
	handler, db := stepServerIn(t, now, nil, dataHome)
	check := func(method, params, want string) string {
		t.Helper()
		got := sendStep(handler, method, params).Body.String()
		if !strings.Contains(got, want) {
			t.Fatalf("%s: %s", method, got)
		}
		return got
	}
	reject := func(method, params string, code int) {
		t.Helper()
		if got := sendStep(handler, method, params).Body.String(); !hasErrorCode(got, code) {
			t.Fatal(got)
		}
	}
	recommend := func(action string, rev int64, reason string) {
		t.Helper()
		want := store.PlanRecommendation{Action: action, Revision: rev, Reason: reason}
		for range 2 {
			if got, err := store.RecommendPlan(t.Context(), db, stepSession); err != nil || got != want {
				t.Fatalf("recommendation %+v: %v", got, err)
			}
		}
	}
	views := func(selector, state, feedback string) string {
		t.Helper()
		var preview struct{ Result rpc.PlanPreviewResult }
		var export struct{ Result rpc.PlanExportResult }
		if err := json.Unmarshal([]byte(check("plan.preview", selector, `"approval":"`+state+`"`)), &preview); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(check("plan.export", selector, `"approval":"`+state+`"`)), &export); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(preview.Result.HTML, "Approval "+state) || !strings.Contains(export.Result.Markdown, "approval "+state) || strings.Contains(export.Result.Markdown, "occurrence") || strings.Contains(export.Result.Markdown, server.URL) {
			t.Fatal(preview, export)
		}
		if feedback != "" && !strings.Contains(preview.Result.HTML, feedback) || feedback == "" && (strings.Contains(preview.Result.HTML, "occurrence") || strings.Contains(preview.Result.HTML, server.URL)) || strings.Contains(preview.Result.HTML, "<img") {
			t.Fatal(preview)
		}
		return export.Result.Markdown
	}
	recommend("import", 0, "")
	reject("plan.approve", decisionOne, rpc.CodePlanNotFound)
	const first = `{"session_id":"` + stepSession + `","markdown":"# Goal\n## Task 3 Three\n### Requirement 2\nKeep selection."}`
	check("plan.import", first, `"revision":1`)
	recommend("approve", 1, "")
	reject("plan.approve", strings.Replace(decisionOne, "revision\":1", "revision\":2", 1), rpc.CodeRevisionNotFound)
	check("plan.reject", rejectOne, `"approval":"rejected"`)
	recommend("correct", 1, "Specify which occurrence stays selected.")
	views(decisionOne, "rejected", "Specify which occurrence stays selected.")
	feedback := "  <img src=" + server.URL + ">\r\n\tИзменить & preserve  "
	params, err := json.Marshal(rpc.PlanDecisionParams{SessionID: stepSession, Revision: 1, Reason: feedback})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		check("plan.reject", string(params), `"approval":"rejected"`)
	}
	recommend("correct", 1, feedback)
	escaped := "  &lt;img src=" + server.URL + "&gt;\r\n\tИзменить &amp; preserve  "
	views(decisionOne, "rejected", escaped)
	check("plan.approve", decisionOne, `"approval":"approved"`)
	recommend("continue", 1, "")
	views(decisionOne, "approved", "")
	check("plan.reject", string(params), `"approval":"rejected"`)
	historical := views(decisionOne, "rejected", escaped)
	var history string
	err = db.QueryRow(`SELECT group_concat(kind||':'||actor_id||':'||coalesce(reason,''),'|') FROM
 (SELECT e.kind,e.actor_id,e.reason FROM events e JOIN command_invocations i USING(session_id,invocation_id)
 WHERE e.revision=1 AND e.recorded_at=? AND e.actor_id=i.actor_id AND i.outcome='succeeded' ORDER BY e.event_id)`, stepEpoch+9).Scan(&history)
	repeated := "plan-rejected:owner:" + feedback
	if err != nil || history != "plan-rejected:reviewer:Specify which occurrence stays selected.|"+repeated+"|"+repeated+"|plan-approved:owner:|"+repeated {
		t.Fatal(history, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = store.OpenIn(t.Context(), dataHome)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler = rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{Now: now, ReadPlan: store.ReadPlan(db), ImportPlan: store.ImportPlan(db, now), ApprovePlan: store.ApprovePlan(db, now), RejectPlan: store.RejectPlan(db, now)})
	recommend("correct", 1, feedback)
	edit := strings.Replace(historical, "Keep selection.", "Keep the second selection.", 1)
	importDoc := func(doc string) string {
		t.Helper()
		raw, err := json.Marshal(rpc.PlanImportParams{SessionID: stepSession, Markdown: doc})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	check("plan.import", importDoc(edit), `"revision":2`)
	recommend("approve", 2, "")
	const latest = `{"session_id":"` + stepSession + `"}`
	pending := views(latest, "pending", "")
	if !strings.Contains(pending, "Keep the second selection.") {
		t.Fatal(pending)
	}
	reject("plan.approve", decisionOne, rpc.CodeStaleRevision)
	reject("plan.reject", rejectOne, rpc.CodeStaleRevision)
	if views(decisionOne, "rejected", escaped) != historical {
		t.Fatal("history changed")
	}
	check("plan.approve", strings.Replace(decisionOne, "revision\":1", "revision\":2", 1), `"approval":"approved"`)
	reject("plan.import", importDoc("# Broken"), rpc.CodeInvalidPlan)
	recommend("continue", 2, "")
	check("plan.import", importDoc(strings.Replace(pending, "pending", "approved", 1)), `"revision":3`)
	recommend("approve", 3, "")
	if draft := views(latest, "pending", ""); !strings.Contains(draft, "approval pending, active revision 2 -->") {
		t.Fatal(draft)
	}
	const other = "c57f0636-9391-43dd-9bcb-00dae2bfba4a"
	if _, err := db.Exec(`INSERT INTO sessions VALUES (?,'ader','prompt','other','main','/missing',1767225600000000,NULL,1767225600000000);
 UPDATE sessions SET finished_at=last_activity_at WHERE session_id=?2`, other, stepSession); err != nil {
		t.Fatal(err)
	}
	check("plan.import", strings.Replace(first, stepSession, other, 1), `"revision":1`)
	views(strings.Replace(decisionOne, stepSession, other, 1), "pending", "")
	reject("plan.approve", decisionOne, rpc.CodeScopeClosed)
	reject("plan.reject", rejectOne, rpc.CodeScopeClosed)
	recommend("finished", 3, "")
	views(decisionOne, "rejected", escaped)
	if requests.Load() != 0 {
		t.Fatal("external request")
	}
}
