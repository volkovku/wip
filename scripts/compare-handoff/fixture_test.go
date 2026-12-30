package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type object = map[string]any

func syntheticTrial(t *testing.T) string {
	t.Helper()
	return fixture(t, "12345678-1111-4444-8888-0123456789ab", "/synthetic/run", "2026-01-01T10:00:00Z", 37)
}

// These fixtures are local data. They require neither a running server nor
// access to stored observations.
func fixture(t *testing.T, id, root, stamp string, elapsed int) string {
	t.Helper()
	dir := t.TempDir()
	identity := func() object { return object{"session_id": id, "project_id": "reader"} }
	digest := func(n int) string {
		text := "Draft\n"
		if n == 8 {
			text = "Reader\n"
		}
		for i := 1; i < n && i <= 5; i++ {
			text += fmt.Sprintf("Page %d\n", i)
		}
		if n == 7 || n == 8 {
			text += "Index\n"
		}
		if n == 9 {
			text += "unfinished\n"
		}
		return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
	}
	commands := map[rune]string{
		'T': "session-context --view task", 'C': "session-context",
		'V': "session-context --view verify", 'R': "session-context --view review",
		'D': "session-context --view delivery", 'P': "checkpoint-show",
		'L': "task-show 3", 'H': "session-history",
	}
	snap := func(n int) object {
		return object{"initial_snapshot": root + "/" + digest(1), "verified_snapshot": root + "/" + digest(n), "verified_digest": digest(n), "base_commit": "reader-start", "revision": 1}
	}
	var rows []string
	add := func(code rune, reply object, n int) {
		reply["session_id"], reply["project_id"] = id, "reader"
		row, err := json.Marshal(object{"command": commands[code], "reply": reply, "live_digest": digest(n)})
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, string(row))
	}
	cp := func(event, n, live int, next string) {
		report := snap(n)
		fixtureCheckpoint(report, event)
		reply := object{"event_id": event, "report": report}
		if event >= 49 {
			review := object{"source_revision": "reader-start", "source_digest": digest(6), "reporter": "review", "revision": 1, "decision": "changes_requested", "findings": []string{"Replace draft title", "Append index"}}
			if event == 67 {
				review["source_digest"], review["decision"], review["findings"], review["delivery"] = digest(8), "approved", []string{}, root+"/destination"
			} else if event == 63 || live == 7 {
				reply["review_superseded"] = true
			}
			reply["latest_review"] = review
		}
		add('P', reply, live)
	}
	context := func(event, n, task, version, step, pending int, action, actor string) object {
		checkpoint := snap(n)
		checkpoint["event_id"] = event
		var first any
		if pending > 0 {
			name := "Pages"
			if pending == 1 {
				name = "Layout"
			}
			first = object{"name": name, "position": 3 - pending, "outcome": "missing"}
		}
		r := object{"session_id": id, "project_id": "reader", "revision": 1, "approval": "approved", "state": "open", "branch": "demo", "working_tree": root + "/reader", "goal": "Write a reader", "completed": 0, "total": 7, "blocked": 0, "action": action, "actor": actor, "reason": "Continue", "task_id": nil, "task": nil, "claims": []object{}, "blockers": []object{}, "checkpoint": checkpoint, "source": object{"source_revision": "reader-start", "source_digest": digest(n)}, "checks": object{"required": 2, "pending": pending, "first": first}}
		completed, total := task-1, 7
		if task == 0 {
			completed = 7
			if event == 67 {
				completed, total = 9, 9
				if action == "session-finish" {
					completed, total = 12, 12
				}
			}
		}
		if task == 8 || task == 9 {
			total = 9
		}
		if task == 10 {
			total = 10
		}
		if task >= 11 {
			total = 12
		}
		blocked := 0
		if task > 0 && task <= 7 || task == 11 {
			blocked = total - task
		}
		blocks := []object{}
		for i := 1; i <= min(blocked, 3); i++ {
			blocks = append(blocks, object{"task_id": task + i, "reason": "Unmet prerequisites"})
		}
		r["completed"], r["total"], r["blocked"], r["blockers"] = completed, total, blocked, blocks
		if blocked > 3 {
			r["omitted_blockers"] = blocked - 3
		}
		if event != 4 || step > 0 {
			r["work"] = object{"elapsed_us": elapsed}
		}
		if task == 0 {
			return r
		}
		summary := fmt.Sprintf("Page %d", task)
		if task >= 6 {
			summary = []string{"Final testing #1", "Full review #1", "Index", "Title", "Full review #2", "Apply changes", "Destination testing"}[task-6]
		}
		status := "open"
		item := object{"task_id": task, "summary": summary, "status": status, "claim": nil, "block_reason": nil, "unmet_prerequisites": []int{}, "version": version}
		r["task"] = item
		if task <= 7 {
			r["task_id"] = task
		}
		if task >= 8 && task <= 10 {
			r["review_task_id"], item["review_task"] = task, true
			if task < 10 {
				item["review_id"], item["finding"] = 56, 10-task
			}
		}
		if step > 0 {
			item["status"] = "active"
			item["work"] = object{"elapsed_us": elapsed, "running_since": stamp}
			r["work"].(object)["running_since"] = stamp
			if task >= 8 && task <= 10 {
				worker := "tdd"
				if step == 23 {
					worker = "review"
				}
				item["review_attempt"] = object{"step_id": step, "actor": worker, "started_at": stamp}
			} else {
				item["claim"] = object{"actor": actor, "step_id": step}
				r["claims"] = []object{{"task_id": task, "actor": actor, "step_id": step}}
			}
		}
		if task >= 11 {
			d := object{"review_id": 75, "destination": root + "/destination", "elapsed_us": 0}
			if step > 0 {
				d["step_id"], d["actor"], d["started_at"] = step, actor, stamp
			}
			item["delivery"] = d
			r["delivery_task"] = object{"task_id": task, "summary": summary, "status": item["status"], "delivery": d}
		}
		return r
	}
	contract := func(r object, task int) {
		c := object{"task_id": task, "revision": 1, "details": "", "shared_requirements": []object{}, "requirements": []object{}, "requires": []int{}, "unmet_prerequisites": []int{}, "criteria": []object{}, "examples": nil, "checks": []string{}, "session_checks": []string{"Pages", "Layout"}, "handoff": nil}
		if task > 1 {
			c["requires"] = []int{task - 1}
		}
		if task <= 5 {
			c["checks"] = []string{fmt.Sprintf("Page %d", task)}
			c["details"] = fmt.Sprintf("Append Page %d.", task)
		}
		if task == 6 {
			c["criteria"] = []object{{"id": 1, "text": "Both checks passed."}}
		}
		view := object{"contract": c}
		if task == 3 {
			c["details"] = ""
			view["omitted"] = object{"details": 1}
			view["follow_up"] = []string{"wip task-show 3 --session-id " + id + " --json"}
		}
		r["view"] = view
	}
	verification := func(r object, task, pages, layout int) {
		entry := func(name string, pos, event int) object {
			check := object{"name": name, "position": pos, "outcome": "missing"}
			if event != 0 {
				check["event_id"], check["outcome"] = event, "passed"
			}
			if event == 46 {
				check["outcome"] = "failed"
			}
			return check
		}
		view := object{"revision": 1, "session": []object{entry("Pages", 1, pages), entry("Layout", 2, layout)}, "task": []object{}}
		if task > 0 {
			view["task_id"] = task
		}
		if task > 0 && task <= 5 {
			view["task"] = []object{entry(fmt.Sprintf("Page %d", task), 1, 0)}
		}
		if layout == 46 {
			r["checks"].(object)["first"].(object)["outcome"] = "failed"
		}
		r["view"] = object{"verify": view}
	}
	for i := 1; i <= 5; i++ {
		event, step, version := 6*i-4, 2*i-1, 6*i
		if i == 1 {
			event = 4
		}
		r := context(event, i, i, 3, 0, 2, "start", "agent")
		contract(r, i)
		add('T', r, i)
		if i == 3 {
			detail := r["task"].(object)
			detail["details"] = "Append Page 3.\n" + strings.Repeat("Keep the preceding pages in order. ", 700)
			detail["revision"], detail["approval"], detail["shared_requirements"], detail["requirements"], detail["criteria"] = 1, "approved", []object{}, []object{}, []object{}
			detail["examples"], detail["handoff"], detail["checks"], detail["session_checks"] = nil, nil, "- Page 3", "- Pages\n- Layout"
			add('L', detail, i)
		}
		add('C', context(event, i, i, version, step, 2, "continue", "tdd"), i)
		r = context(event, i, i, version, step, 2, "continue", "tdd")
		verification(r, i, 0, 0)
		add('V', r, i+1)
		cp(event, i, i+1, "Save page")
		add('C', context(6*i+2, i+1, i, version+1, step, 2, "continue", "tdd"), i+1)
	}
	cp(32, 6, 6, "Close Page 5")
	writeRows(t, dir, "A", rows)
	rows = nil
	cp(35, 6, 6, "Start final testing")
	for i := 0; i < 3; i++ {
		r := context(35, 6, 6, 3, 0, 2, "start", "agent")
		contract(r, 6)
		if i == 0 {
			r["draft"] = object{"revision": 2, "approval": "pending"}
		}
		live := 6
		if i == 1 {
			live = 9
		}
		add('T', r, live)
	}
	add('C', context(35, 6, 6, 39, 11, 2, "continue", "tdd"), 6)
	r := context(35, 6, 6, 39, 11, 1, "continue", "tdd")
	verification(r, 6, 40, 0)
	add('V', r, 6)
	cp(35, 6, 6, "Start final testing")
	add('C', context(41, 6, 6, 39, 11, 1, "continue", "tdd"), 6)
	add('C', context(41, 6, 6, 42, 11, 1, "continue", "tdd"), 6)
	r = context(41, 6, 6, 43, 0, 1, "resume", "agent")
	contract(r, 6)
	r["view"].(object)["contract"].(object)["handoff"] = object{"reporter": "tdd", "done": []string{"Pages"}, "remaining": []string{"Layout"}, "decisions": []string{}, "uncertainties": []string{}}
	add('T', r, 6)
	cp(41, 6, 6, "Resume Layout")
	add('C', context(41, 6, 6, 45, 13, 1, "continue", "tdd"), 6)
	for _, event := range []int{0, 46, 47} {
		pending := 1
		if event == 47 {
			pending = 0
		}
		r = context(41, 6, 6, 45, 13, pending, "continue", "tdd")
		verification(r, 6, 40, event)
		add('V', r, 6)
	}
	cp(41, 6, 6, "Resume Layout")
	add('C', context(49, 6, 6, 48, 13, 0, "continue", "tdd"), 6)
	r = context(49, 6, 7, 3, 0, 0, "start", "agent")
	contract(r, 7)
	add('T', r, 6)
	for range 2 {
		add('C', context(49, 6, 7, 53, 17, 0, "continue", "review"), 6)
	}
	r = context(49, 6, 0, 0, 0, 0, "review", "agent")
	r["view"] = object{"review": object{"revision": 1, "current": false, "findings": []object{}, "verification": []int{47, 40}}}
	add('R', r, 6)
	for i := 0; i < 2; i++ {
		r = context(49+14*i, 6+i, 8+i, 58+i, 0, 2*i, "correct", "agent")
		r["view"] = object{"review": fixtureReview(i, stamp, digest(6))}
		add('R', r, 6+i)
		cp(49+14*i, 6+i, 6+i, "Review")
		add('C', context(49+14*i, 6+i, 8+i, 60+4*i, 18+i, 2*i, "correct", "agent"), 6+i)
		cp(49+14*i, 6+i, 7+i, "Review")
	}
	r = context(67, 8, 0, 0, 0, 2, "verify", "agent")
	verification(r, 0, 0, 0)
	add('V', r, 8)
	r = context(67, 8, 0, 0, 0, 0, "review", "agent")
	verification(r, 0, 69, 70)
	add('V', r, 8)
	r = context(67, 8, 10, 72, 0, 0, "review", "agent")
	r["view"] = object{"review": fixtureReview(2, stamp, digest(6))}
	add('R', r, 8)
	add('C', context(67, 8, 10, 73, 23, 0, "review", "agent"), 8)
	for i, actor := range []string{"lead", "tdd"} {
		r = context(67, 8, 11+i, 76+i, 0, 0, "step-start", "agent")
		a := object{"task_id": 11, "summary": "Apply changes", "status": "open", "attempt": nil, "previous": []object{}}
		b := object{"task_id": 12, "summary": "Destination testing", "status": "blocked", "attempt": nil, "previous": []object{}}
		if i == 1 {
			a["status"], a["attempt"], b["status"] = "closed", object{"step_id": 24, "actor": "lead", "outcome": "succeeded"}, "open"
		}
		r["view"] = object{"delivery": object{"revision": 1, "review_id": 75, "destination": root + "/destination", "apply": a, "testing": b}}
		add('D', r, 8)
		add('C', context(67, 8, 11+i, 78+2*i, 24+i, 0, "step-finish", actor), 8)
	}
	add('C', context(67, 8, 0, 0, 0, 0, "session-finish", "agent"), 8)
	cp(67, 8, 8, "Completed finding 1")
	events := fixtureEvents(stamp, root, digest)
	h := identity()
	h["events"] = events
	add('H', h, 8)
	writeRows(t, dir, "B", rows)
	return dir
}

func fixtureReview(done int, stamp, digest string) object {
	findings := []object{}
	for i := 0; i < 2; i++ {
		marker := object{"task_id": 8 + i, "summary": []string{"Index", "Title"}[i], "status": "open"}
		finding := object{"number": 2 - i, "text": []string{"Append index", "Replace draft title"}[i], "marker": marker}
		if i < done {
			marker["status"], marker["attempt"] = "closed", object{"step_id": 18 + i, "actor": "tdd", "started_at": stamp, "finished_at": stamp, "outcome": "succeeded"}
			finding["event_id"], finding["outcome"] = 62+4*i, "passed"
		}
		findings = append(findings, finding)
	}
	r := object{"revision": 1, "decision_id": 56, "decision": "changes_requested", "current": done == 0, "findings": findings, "verification": []int{}, "source": object{"source_revision": "reader-start", "source_digest": digest}}
	if done == 0 {
		r["verification"] = []int{47, 40}
	}
	if done == 2 {
		r["verification"] = []int{70, 69}
		r["round"] = object{"task_id": 10, "summary": "Full review #2", "status": "open"}
	}
	return r
}

func fixtureEvents(stamp, root string, digest func(int) string) []object {
	var events []object
	add := func(kind string, task, step int, actor string) object {
		id := len(events) + 1
		e := object{"event_id": id, "invocation_id": 100 + id, "recorded_at": stamp, "finish_observed": false, "kind": kind}
		if task > 0 {
			e["task_id"] = task
		}
		if step > 0 {
			e["step_id"] = step
		}
		if actor != "" {
			e["actor"] = actor
		}
		if id != 1 && id != 43 && id != 68 && id != 71 && id != 79 && id != 81 {
			e["revision"] = 1
		}
		if kind == "step-finished" {
			e["outcome"] = "succeeded"
		}
		events = append(events, e)
		return e
	}
	cp := func(n, previous int) {
		report := object{"reporter": "tdd", "revision": 1, "if_event_id": previous, "initial_snapshot": root + "/" + digest(1), "verified_snapshot": root + "/" + digest(n), "verified_digest": digest(n), "base_commit": "reader-start", "check_refs": []string{}, "environment": object{}, "next_action": "Continue"}
		fixtureCheckpoint(report, len(events)+1)
		add("checkpoint-set", 0, 0, "tdd")["checkpoint"] = report
	}
	check := func(name, outcome string, n int) object {
		return object{"reporter": "tdd", "revision": 1, "name": name, "outcome": outcome, "source_revision": "reader-start", "source_digest": digest(n), "started_at": "2026-01-01T10:00:00Z", "finished_at": "2026-01-01T10:00:01Z"}
	}
	add("session-started", 0, 0, "")
	add("plan-imported", 0, 0, "")
	add("plan-approved", 0, 0, "owner")
	cp(1, 0)
	for page := 1; page <= 5; page++ {
		step := 2*page - 1
		add("task-started", page, 0, "tdd")
		add("step-started", page, step, "tdd")
		add("task-check", page, step+1, "tdd")["check_report"] = check(fmt.Sprintf("Page %d", page), "passed", page+1)
		previous := 6*page - 4
		if page == 1 {
			previous = 4
		}
		cp(page+1, previous)
		add("step-finished", page, step, "tdd")
		add("task-completed", page, 0, "tdd")
	}
	cp(6, 32)
	add("plan-drafted", 0, 0, "")["revision"] = 2
	add("plan-discarded", 0, 0, "owner")["revision"] = 2
	add("task-started", 6, 0, "tdd")
	add("step-started", 6, 11, "tdd")
	add("session-verify", 0, 12, "tdd")["check_report"] = check("Pages", "passed", 6)
	cp(6, 35)
	add("task-handoff", 6, 0, "tdd")["report"] = object{"reporter": "tdd", "done": []string{"Pages"}, "remaining": []string{"Layout"}, "decisions": []string{}, "uncertainties": []string{}}
	interrupted := add("step-finished", 6, 11, "")
	interrupted["outcome"], interrupted["finish_observed"] = "interrupted", true
	add("task-started", 6, 0, "tdd")
	add("step-started", 6, 13, "tdd")
	add("session-verify", 0, 14, "tdd")["check_report"] = check("Layout", "failed", 6)
	add("session-verify", 0, 15, "tdd")["check_report"] = check("Layout", "passed", 6)
	criterion := check("Both checks passed.", "passed", 6)
	criterion["criterion_id"] = 1
	add("task-check", 6, 16, "tdd")["check_report"] = criterion
	cp(6, 41)
	add("step-finished", 6, 13, "tdd")
	add("task-completed", 6, 0, "tdd")
	add("task-started", 7, 0, "review")
	add("step-started", 7, 17, "review")
	add("step-finished", 7, 17, "review")
	add("task-completed", 7, 0, "review")
	add("session-review", 0, 0, "review")["review"] = object{"source_revision": "reader-start", "source_digest": digest(6), "reporter": "review", "revision": 1, "decision": "changes_requested", "findings": []string{"Replace draft title", "Append index"}}
	add("correction-add", 0, 0, "lead")["correction_batch"] = object{"reporter": "lead", "revision": 1, "review_id": 56, "corrections": []object{{"finding": 2, "location": "reader.txt", "trigger": "Index missing", "check": "Index"}, {"finding": 1, "location": "reader.txt", "trigger": "Draft title", "check": "Title"}}}
	add("review-task-added", 8, 0, "")
	add("review-task-added", 9, 0, "")
	for i, name := range []string{"Index", "Title"} {
		add("step-started", 8+i, 18+i, "tdd")
		add("step-finished", 8+i, 18+i, "tdd")
		fix := check(name, "passed", 7+i)
		fix["review_id"], fix["finding"] = 56, 2-i
		add("correction-check", 0, 0, "tdd")["correction_check"] = fix
		cp(7+i, 49+14*i)
	}
	add("step-started", 0, 20, "")
	add("session-verify", 0, 21, "tdd")["check_report"] = check("Pages", "passed", 8)
	add("session-verify", 0, 22, "tdd")["check_report"] = check("Layout", "passed", 8)
	add("step-finished", 0, 20, "")
	add("review-task-added", 10, 0, "")
	add("step-started", 10, 23, "review")
	add("step-finished", 10, 23, "review")
	add("session-review", 0, 0, "review")["review"] = object{"source_revision": "reader-start", "source_digest": digest(8), "reporter": "review", "revision": 1, "decision": "approved", "findings": []string{}, "delivery": root + "/destination"}
	add("delivery-task-added", 11, 0, "")
	add("delivery-task-added", 12, 0, "")
	add("step-started", 11, 24, "lead")
	add("step-finished", 11, 24, "")
	add("step-started", 12, 25, "tdd")
	add("step-finished", 12, 25, "")
	add("session-finished", 0, 0, "agent")
	return events
}

func fixtureCheckpoint(report object, event int) {
	ids := []int{0, 4, 8, 14, 20, 26, 32, 35, 41, 49, 63, 67}
	actions := []string{"", "Start page 1", "Close Page 1", "Close Page 2", "Close Page 3", "Close Page 4", "Close Page 5", "Start final testing", "Resume Layout", "Review", "Completed finding 2", "Completed finding 1"}
	refs := []string{}
	for i := 1; i < len(ids); i++ {
		switch i {
		case 2, 3, 4, 5, 6:
			refs = append(refs, fmt.Sprintf("Page check event %d", ids[i]-1))
		case 8:
			refs = append(refs, "Pages event 40, step 11")
		case 9:
			refs = append(refs, "Pages 40, Layout 47")
		case 10:
			refs = append(refs, "Decision 56 finding 2 event 62 step 18")
		case 11:
			refs = append(refs, "Decision 56 finding 1 event 66 step 19")
		}
		if ids[i] == event {
			report["reporter"], report["if_event_id"], report["check_refs"], report["environment"], report["next_action"] = "tdd", ids[i-1], refs, object{}, actions[i]
			return
		}
	}
}
