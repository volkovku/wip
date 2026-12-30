package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func TestReplayNormalization(t *testing.T) {
	binary := buildCommand(t)
	left := syntheticTrial(t)
	right := fixture(t, "87654321-1111-4444-8888-0123456789ab", "/synthetic/other", "2026-02-01T10:00:00Z", 921)
	checkCommand(t, binary, left, right, "")
}

func TestReplayReply(t *testing.T) {
	binary := buildCommand(t)
	for _, tc := range []struct {
		name, phase, field string
		row                int
		replace            func([]string) string
	}{
		{"malformed", "A", "row", 1, func(rows []string) string { return rows[0] + "{" }},
		{"wrong reply", "A", "reply.revision", 1, func(rows []string) string {
			return strings.Replace(rows[3], "checkpoint-show", "session-context --view task", 1)
		}},
		{"missing required null", "A", "reply.task.claim", 1, func(rows []string) string { return strings.Replace(rows[0], `"claim":null,`, "", 1) }},
		{"null array", "A", "reply.claims", 1, func(rows []string) string { return strings.Replace(rows[0], `"claims":[]`, `"claims":null`, 1) }},
		{"wrong type", "A", "reply.view.contract.task_id", 1, func(rows []string) string {
			return strings.Replace(rows[0], `"session_checks":["Pages","Layout"],"shared_requirements":[],"task_id":1`, `"session_checks":["Pages","Layout"],"shared_requirements":[],"task_id":"1"`, 1)
		}},
		{"missing history", "B", "reply.events", 40, func(rows []string) string { return strings.Replace(rows[39], `"events":[`, `"other":[`, 1) }},
		{"wrong follow-up", "A", "reply.view.follow_up", 11, func(rows []string) string { return strings.Replace(rows[10], "task-show 3", "task-show 4", 1) }},
		{"truncated lookup", "A", "reply.details", 12, func(rows []string) string {
			start := strings.Index(rows[11], "Append Page 3.")
			end := strings.Index(rows[11][start:], `"`) + start
			return rows[11][:start+16501] + rows[11][end:]
		}},
		{"wrong lookup", "A", "reply.task_id", 12, func(rows []string) string { return strings.Replace(rows[11], `"task_id":3`, `"task_id":4`, 1) }},
		{"wrong marker", "B", "reply.view.review.findings[0].marker.task_id", 22, func(rows []string) string { return strings.Replace(rows[21], `"task_id":8}`, `"task_id":88}`, 1) }},
		{"stale version", "B", "reply.task.version", 9, func(rows []string) string { return rows[7] }},
		{"swapped repeat", "B", "reply.checks.first.outcome", 14, func(rows []string) string { return rows[12] }},
		{"missing next action", "B", "reply.report.next_action", 11, func(rows []string) string { return strings.Replace(rows[10], `"next_action":"Resume Layout",`, "", 1) }},
		{"missing references", "B", "reply.report.check_refs", 27, func(rows []string) string {
			return strings.Replace(rows[26], `"check_refs":[`, `"check_refs":[],"other":[`, 1)
		}},
		{"wrong predecessor", "B", "reply.report.if_event_id", 11, func(rows []string) string { return strings.Replace(rows[10], `"if_event_id":35`, `"if_event_id":7`, 1) }},
		{"wrong history predecessor", "B", "reply.events[40].checkpoint.if_event_id", 40, func(rows []string) string { return strings.Replace(rows[39], `"if_event_id":35`, `"if_event_id":7`, 1) }},
		{"wrong checkpoint", "B", "reply.event_id", 11, func(rows []string) string { return rows[0] }},
		{"wrong source in lookup", "A", "live_digest", 12, func(rows []string) string {
			return strings.Replace(rows[11], "fb8e2f0e68dbd1dfedf61dcd5bef229d00cea2ee25ef3945419546b97d2bfbd1", strings.Repeat("0", 63)+"4", 1)
		}},
		{"wrong correction source", "B", "live_digest", 25, func(rows []string) string {
			return strings.Replace(rows[24], "249c5b6c9f81ac825a0de87c875805c251adc2b72345007aed2f56f6abb4c03b", "655d5b1df9fe2ce7a10b362650a4a4b0ae743cbdd42f8ccad288c14312fa4f0e", 1)
		}},
		{"wrong delivered source", "B", "reply.report.verified_digest", 39, func(rows []string) string {
			old, new := "655d5b1df9fe2ce7a10b362650a4a4b0ae743cbdd42f8ccad288c14312fa4f0e", "249c5b6c9f81ac825a0de87c875805c251adc2b72345007aed2f56f6abb4c03b"
			return strings.Replace(strings.Replace(rows[38], "/"+old, "/"+new, 1), `"verified_digest":"`+old, `"verified_digest":"`+new, 1)
		}},
		{"missing review", "B", "reply.latest_review", 23, func(rows []string) string { return strings.Replace(rows[22], `"latest_review":`, `"other":`, 1) }},
		{"wrong checkpoint digest", "B", "live_digest", 25, func(rows []string) string { return rows[22] }},
		{"wrong final digest", "B", "live_digest", 40, func(rows []string) string {
			return strings.Replace(rows[39], "655d5b1df9fe2ce7a10b362650a4a4b0ae743cbdd42f8ccad288c14312fa4f0e", strings.Repeat("0", 63)+"4", 1)
		}},
		{"missing verification", "B", "reply.view.review.verification", 32, func(rows []string) string { return strings.Replace(rows[31], "[70,69]", "[]", 1) }},
		{"wrong correction review", "B", "reply.events[61].correction_check.review_id", 40, func(rows []string) string {
			return strings.Replace(rows[39], `"review_id":56,"revision":1,"source_digest":"249c`, `"review_id":999,"revision":1,"source_digest":"249c`, 1)
		}},
		{"missing report source", "B", "reply.events[45].check_report.source_digest", 40, func(rows []string) string {
			return strings.Replace(rows[39], `"name":"Layout","outcome":"failed","reporter":"tdd","revision":1,"source_digest"`, `"name":"Layout","outcome":"failed","reporter":"tdd","revision":1,"other"`, 1)
		}},
		{"wrong decision", "B", "reply.view.review.decision_id", 22, func(rows []string) string {
			return strings.Replace(rows[21], `"decision_id":56`, `"decision_id":55`, 1)
		}},
		{"wrong drift", "B", "live_digest", 3, func(rows []string) string { return rows[3] }},
		{"unrelated root", "A", "reply.checkpoint.initial_snapshot", 1, func(rows []string) string { return strings.Replace(rows[0], "/synthetic/run/", "/synthetic/other/", 1) }},
		{"changed source", "B", "reply.source.source_digest", 14, func(rows []string) string {
			return strings.Replace(rows[13], `"source_digest":"1`, `"source_digest":"2`, 1)
		}},
		{"wrong event time", "B", "reply.events[0].recorded_at", 40, func(rows []string) string { return strings.Replace(rows[39], "2026-01-01T10:00:00Z", "tomorrow", 1) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := syntheticTrial(t)
			rows := readRows(t, dir, tc.phase)
			rows[tc.row-1] = tc.replace(rows)
			writeRows(t, dir, tc.phase, rows)
			checkCommand(t, binary, dir, dir, "left "+tc.phase+strconv.Itoa(tc.row)+" "+tc.field)
		})
	}
}

func TestReplaySelectors(t *testing.T) {
	binary := buildCommand(t)
	left, right := syntheticTrial(t), syntheticTrial(t)
	for i, dir := range []string{left, right} {
		rows := readRows(t, dir, "B")
		value := []string{"9007199254740992", "9007199254740993"}[i]
		rows[13] = strings.Replace(rows[13], `"verify":{`, `"verify":{"future_steps":{"open":[{"step_id":`+value+`,"name":"Clock","task_id":null,"state":"open"}],"recent":[]},`, 1)
		writeRows(t, dir, "B", rows)
	}
	checkCommand(t, binary, left, left, "")
	checkCommand(t, binary, left, right, "right B14 reply.view.verify.future_steps.open[0].step_id")
}

func TestReplayAttemptClocks(t *testing.T) {
	binary := buildCommand(t)
	left := syntheticTrial(t)
	for _, tc := range []struct {
		row                          int
		original, replacement, field string
	}{
		{26, `"finished_at":"2026-01-01T10:00:00Z"`, `"finished_at":"2025-01-01T10:00:00Z"`, "reply.view.review.findings[0].marker.attempt.finished_at"},
		{34, `"elapsed_us":0`, `"elapsed_us":4000`, "reply.delivery_task.delivery.elapsed_us"},
		{35, `"elapsed_us":0`, `"elapsed_us":4000`, "reply.delivery_task.delivery.elapsed_us"},
	} {
		right := syntheticTrial(t)
		rows := readRows(t, right, "B")
		rows[tc.row-1] = strings.Replace(rows[tc.row-1], tc.original, tc.replacement, 1)
		writeRows(t, right, "B", rows)
		checkCommand(t, binary, left, right, "right B"+strconv.Itoa(tc.row)+" "+tc.field)
	}
}

func TestReplayRoleContradictions(t *testing.T) {
	binary := buildCommand(t)
	for _, tc := range []struct {
		phase string
		row   int
		field string
		value any
	}{
		{"A", 3, "view.verify.task.0.event_id", 7},
		{"B", 4, "checkpoint.blocker", "blocked"},
		{"B", 4, "view.contract.unmet_prerequisites", []int{5}},
		{"B", 21, "review_task_id", 9},
		{"B", 22, "task.review_superseded", true},
		{"B", 34, "view.delivery.testing.attempt", object{"actor": "tdd", "step_id": 25, "outcome": "succeeded"}},
		{"B", 34, "view.delivery.testing.previous", []object{{"actor": "tdd", "step_id": 25, "outcome": "succeeded"}}},
		{"B", 36, "delivery_task.status", "closed"},
		{"B", 4, "view.contract.requires", []int{4}},
		{"B", 22, "view.review.findings.0.marker.superseded", true},
		{"B", 21, "view.review.target", 7},
		{"B", 4, "task.omitted_prerequisites", 1},
		{"B", 4, "blockers.0.task_id", 6},
		{"B", 4, "task.review_id", 56},
		{"B", 36, "delivery_task.review_task", true},
		{"B", 4, "checkpoint.task_id", 6},
		{"B", 4, "view.contract.handoff", object{"reporter": "tdd", "done": []string{}, "remaining": []string{}, "decisions": []string{}, "uncertainties": []string{}}},
		{"B", 22, "view.review.round", object{"task_id": 10, "summary": "Review", "status": "open"}},
	} {
		t.Run(tc.field, func(t *testing.T) {
			dir := syntheticTrial(t)
			rows := readRows(t, dir, tc.phase)
			var row object
			if err := json.Unmarshal([]byte(rows[tc.row-1]), &row); err != nil {
				t.Fatal(err)
			}
			keys := strings.Split(tc.field, ".")
			var target any = row["reply"]
			diagnostic := "reply"
			for _, key := range keys[:len(keys)-1] {
				if i, err := strconv.Atoi(key); err == nil {
					target = target.([]any)[i]
					diagnostic += "[" + key + "]"
				} else {
					target = target.(object)[key]
					diagnostic += "." + key
				}
			}
			key := keys[len(keys)-1]
			target.(object)[key] = tc.value
			data, err := json.Marshal(row)
			if err != nil {
				t.Fatal(err)
			}
			rows[tc.row-1] = string(data)
			writeRows(t, dir, tc.phase, rows)
			checkCommand(t, binary, dir, dir, "left "+tc.phase+strconv.Itoa(tc.row)+" "+diagnostic+"."+key)
		})
	}
}

func TestReplayEarliestError(t *testing.T) {
	binary := buildCommand(t)
	left, right := syntheticTrial(t), syntheticTrial(t)
	rows := readRows(t, left, "A")
	rows[0] = strings.Replace(rows[0], `"task_id":1,"unmet_prerequisites"`, `"task_id":2,"unmet_prerequisites"`, 1)
	writeRows(t, left, "A", append(rows[:11], rows[12:]...))
	checkCommand(t, binary, left, right, "left A1 reply.task.task_id")

	rows = readRows(t, right, "B")
	rows[13] = rows[12]
	rows[39] = "{"
	writeRows(t, right, "B", rows)
	checkCommand(t, binary, syntheticTrial(t), right, "right B14 reply.checks.first.outcome")
}

func TestReplayNamedSteps(t *testing.T) {
	binary := buildCommand(t)
	const empty = `"named_steps":{"open":[],"recent":[]},`
	const active = `"named_steps":{"open":[{"step_id":20,"name":"Final testing #2","task_id":null,"state":"open"}],"recent":[]},`
	trial := func(t *testing.T) string {
		t.Helper()
		dir := syntheticTrial(t)
		for _, phase := range []string{"A", "B"} {
			rows := readRows(t, dir, phase)
			for i, row := range rows {
				steps := empty
				if phase == "B" && i == 30 {
					steps = active
				}
				rows[i] = strings.Replace(row, `"verify":{`, `"verify":{`+steps, 1)
			}
			writeRows(t, dir, phase, rows)
		}
		return dir
	}
	valid := trial(t)
	checkCommand(t, binary, valid, valid, "")
	addition := trial(t)
	rows := readRows(t, addition, "B")
	rows[30] = strings.Replace(rows[30], active, strings.Replace(active, `"state":"open"`, `"state":"open","future":true`, 1), 1)
	writeRows(t, addition, "B", rows)
	checkCommand(t, binary, addition, addition, "")
	checkCommand(t, binary, valid, addition, "right B31 reply.view.verify.named_steps.open[0].future")
	for _, tc := range []struct {
		name, phase string
		row         int
		old, new    string
	}{
		{"missing section", "A", 8, empty, ""},
		{"late section", "A", 3, empty, ""},
		{"missing step", "B", 31, active, empty},
		{"unexpected step", "B", 30, empty, active},
		{"wrong ID", "B", 31, `"step_id":20`, `"step_id":0`},
		{"wrong name", "B", 31, "Final testing #2", "Final testing #1"},
		{"wrong scope", "B", 31, `"name":"Final testing #2","task_id":null`, `"name":"Final testing #2","task_id":6`},
		{"missing scope", "B", 31, `"name":"Final testing #2","task_id":null,`, `"name":"Final testing #2",`},
		{"wrong state", "B", 31, `"task_id":null,"state":"open"`, `"task_id":null,"state":"finished"`},
		{"empty open outcome", "B", 31, `"task_id":null,"state":"open"`, `"task_id":null,"state":"open","outcome":""`},
		{"null open outcome", "B", 31, `"task_id":null,"state":"open"`, `"task_id":null,"state":"open","outcome":null`},
		{"open outcome", "B", 31, `"task_id":null,"state":"open"`, `"task_id":null,"state":"open","outcome":"succeeded"`},
		{"recent entry", "B", 31, `"recent":[]`, `"recent":[{"step_id":19,"name":"Earlier","task_id":null,"state":"finished","outcome":"failed"}]`},
		{"missing recent", "B", 31, `,"recent":[]`, ""},
		{"null open", "B", 30, `"open":[]`, `"open":null`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := trial(t)
			rows := readRows(t, dir, tc.phase)
			row := rows[tc.row-1]
			if !strings.Contains(row, tc.old) {
				t.Fatal("missing test input")
			}
			rows[tc.row-1] = strings.Replace(row, tc.old, tc.new, 1)
			writeRows(t, dir, tc.phase, rows)
			at := tc.row
			if tc.name == "late section" {
				at = 8
			}
			checkCommand(t, binary, dir, dir, "left "+tc.phase+strconv.Itoa(at)+" reply.view.verify.named_steps")
			checkCommand(t, binary, valid, dir, "right "+tc.phase+strconv.Itoa(at)+" reply.view.verify.named_steps")
		})
	}
}
