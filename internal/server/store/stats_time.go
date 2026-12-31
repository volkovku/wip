package store

import (
	"cmp"
	"slices"

	"github.com/volkovku/wip/internal/rpc"
)

type statsInterval struct{ start, end int64 }

type statsGroup struct {
	rpc.StatsGroup
	clock workClock
}

func (group *statsGroup) add(parts []statsInterval) {
	group.Attempts++
	for _, part := range parts {
		group.clock.points = append(group.clock.points, boundary{at: part.start, steps: 1}, boundary{at: part.end, steps: -1})
	}
}

func (group *statsGroup) total() rpc.StatsGroup {
	group.ElapsedUS, _, _ = group.clock.elapsed(nil, true)
	return group.StatsGroup
}

// Intersect the clipped attempts with the exact intervals used by the task
// clock. A correction report and its enclosing marker can both contribute
// time to the same attempt, even if the reported dates are outside the wall.
func (h *statsHistory) intervals(clocks *taskClocks, end int64, finished bool) map[int64][]statsInterval {
	parts := map[int64][]statsInterval{}
	for _, clock := range clocks.clocks {
		allowed := []statsInterval{}
		last, running := clock.intervals(clocks.global, true, func(a, b int64) {
			allowed = append(allowed, statsInterval{a, b})
		})
		if running && !finished && last < end {
			allowed = append(allowed, statsInterval{last, end})
		}
		for _, step := range slices.Concat(clock.completed, clock.attempt) {
			event := h.byID[step.event]
			if event == nil {
				continue
			}
			if event.Kind == "correction-check" {
				event.StartedAt = statsStamp(step.start)
				event.FinishedAt = statsStamp(step.end.Int64)
			}
			limit := end
			if step.end.Valid {
				limit = step.end.Int64
			}
			parts[step.event] = clippedStatsIntervals(allowed, step.start, limit)
		}
	}
	// Linked reports have no separate clock. Bound their displayed duration
	// to the active parts of their own attempt, including review holds.
	for i := range h.events {
		event := &h.events[i]
		if event.testingAttempt != 0 && event.start.Valid && event.end.Valid {
			parts[event.EventID] = clippedStatsIntervals(parts[event.testingAttempt], event.start.Int64, event.end.Int64)
		}
	}
	return parts
}

func clippedStatsIntervals(allowed []statsInterval, start, limit int64) []statsInterval {
	var parts []statsInterval
	i, _ := slices.BinarySearchFunc(allowed, start, func(p statsInterval, at int64) int {
		if p.end <= at {
			return -1
		}
		return 1
	})
	for _, p := range allowed[i:] {
		if p.start >= limit {
			break
		}
		a, b := max(start, p.start), min(limit, p.end)
		if b > a {
			parts = append(parts, statsInterval{a, b})
		}
	}
	return parts
}

type retryKey struct {
	statsScope
	kind, name             string
	lateDigest             string
	review, finding, round int64
	criterion              int64
}

func (e *statsEvent) key() retryKey {
	key := retryKey{statsScope: statsScope{e.Revision, e.TaskID}, kind: e.Kind, name: e.name, review: e.ReviewID, finding: e.Finding, round: e.Round}
	key.lateDigest = e.lateDigest
	if e.criterion != 0 {
		key.criterion = e.criterion
		key.name = ""
	}
	if key.revision == 0 {
		key.revision = e.activeRevision
	}
	if e.claim || e.RegistrationID != 0 && e.Kind == "step-started" {
		key.name = ""
	}
	if e.Finding != 0 {
		key.kind = "correction"
		key.name = ""
		key.task = 0
	}
	return key
}

func (h *statsHistory) summarize(report *rpc.SessionStats, clocks *taskClocks, start, end int64) {
	parts := h.intervals(clocks, end, report.FinishedAt != nil)
	actors := map[string]*statsGroup{}
	sources := map[rpc.Source]*statsGroup{}
	stages := map[string]*statsGroup{}
	for _, key := range rpc.StatsStages {
		stages[key] = &statsGroup{StatsGroup: rpc.StatsGroup{Key: key}}
	}
	previous := map[retryKey]*statsEvent{}
	finishes := map[int64]*statsEvent{}
	checks := newStatsChecks()
	reviews := map[statsScope]*statsEvent{}
	delivery := map[int64][]*statsEvent{}
	retireFinal := func(revision, cause int64, source *rpc.Source) {
		scope := statsScope{revision: revision}
		old := reviews[scope]
		if old == nil || old.Outcome != "approved" || source != nil && old.Source != nil && *old.Source == *source {
			return
		}
		old.SupersededBy = cause
		for _, attempt := range delivery[old.EventID] {
			attempt.SupersededBy = cause
		}
		delete(reviews, scope)
	}
	requests := map[statsScope]*statsEvent{}
	paired := map[int64]bool{}
	for i := range h.events {
		e := &h.events[i]
		if e.ReportEventID != 0 {
			paired[e.ReportEventID] = true
		}
	}
	for i := range h.events {
		e := &h.events[i]
		scope := statsScope{e.Revision, e.TaskID}
		switch e.Kind {
		case "task-review", "session-review":
			if e.Outcome == "" {
				report.Counts.Requests++
				if old := requests[scope]; old != nil {
					old.SupersededBy = e.EventID
				}
				requests[scope] = e
				continue
			}
			checks.decision(e)
			report.Counts.Reviews++
			report.Counts.Findings += e.findings
			if old := reviews[scope]; old != nil {
				old.SupersededBy = e.EventID
			}
			reviews[scope] = e
			if !paired[e.EventID] {
				report.Counts.Untimed++
			}
			continue
		case "step-started":
			if e.FinishEventID != 0 {
				finishes[e.FinishEventID] = e
			}
			if e.Stage == "transfer" || e.Stage == "destination_testing" {
				delivery[e.ReviewID] = append(delivery[e.ReviewID], e)
			}
		case "step-finished":
			if attempt := finishes[e.EventID]; attempt != nil {
				previous[attempt.key()] = attempt
			}
			continue
		case "plan-approved":
			// Only activation, not draft publication or rejection, retires
			// prior final approvals. Keep the first cause when work resumes.
			for prior := range reviews {
				if prior.task == 0 && prior.revision < e.Revision {
					retireFinal(prior.revision, e.EventID, nil)
				}
			}
		case "checkpoint-set":
			checks.checkpoint(e)
			if e.checkpoint.Digest != "" {
				retireFinal(e.Revision, e.EventID, &e.checkpoint)
			}
		case "review-task-added", "delivery-task-added", "testing-task-added":
			// A first marker applies the marked workflow to earlier evidence.
			run := checks.sessionRun(e.Revision)
			run.marked = true
			old := reviews[statsScope{revision: e.Revision}]
			if old != nil && (old.Source == nil || old.findings != 0 || old.EventID <= run.lastCorrection) {
				retireFinal(e.Revision, e.EventID, nil)
			}
		case "correction-check":
			checks.correction(e)
			// Marked rounds require renewed final evidence after any fix,
			// including a failed attempt. Legacy early fixes only change
			// the active source when they pass on a different pair.
			if checks.session[e.Revision].marked || e.TaskID == 0 {
				retireFinal(e.Revision, e.EventID, nil)
			} else if e.Outcome == "passed" && e.Source != nil {
				retireFinal(e.Revision, e.EventID, e.Source)
			}
		case "task-reopened":
			retireFinal(e.Revision, e.EventID, nil)
			checks.reopened[e.TaskID] = e.EventID
			checks.reopened[0] = e.EventID
			if old := reviews[scope]; old != nil {
				old.SupersededBy = e.EventID
				delete(reviews, scope)
			}
			if old := requests[scope]; old != nil {
				old.SupersededBy = e.EventID
				delete(requests, scope)
			}
		case "task-check", "session-verify":
			if e.Outcome == "invalidated" {
				if old := checks.invalidate(e); old != nil {
					old.InvalidatedBy = e.EventID
					if previous[old.key()] == old {
						delete(previous, old.key())
					}
				}
			}
			// Validate against the preceding run. A complete invalidation can
			// itself change the effective source when no anchor is active.
			if e.Kind == "session-verify" {
				if source := checks.sessionReport(e); source != nil {
					retireFinal(e.Revision, e.EventID, source)
				}
			}
			if e.Outcome == "invalidated" {
				continue
			}
			checks.record(e)
		}
		if e.Stage == "" || paired[e.EventID] {
			continue
		}
		if e.Outcome == "" {
			e.Outcome = "running"
		}
		key := e.key()
		if old := previous[key]; old != nil {
			switch old.Outcome {
			case "failed", "cancelled", "interrupted":
				e.RetryOf = old.EventID
				report.Counts.Retries++
			}
		}
		// Only a completed attempt can supply the next retry. A concurrent
		// start consumes that result once, before its own finish is known.
		if e.Kind == "step-started" {
			delete(previous, key)
		} else {
			previous[key] = e
		}
		report.Counts.Attempts++
		switch e.Outcome {
		case "failed":
			report.Counts.Failures++
		case "cancelled":
			report.Counts.Cancelled++
		case "interrupted":
			report.Counts.Interrupted++
		}
		intervals := parts[e.EventID]
		if e.ReportEventID != 0 {
			intervals = append(intervals, parts[e.ReportEventID]...)
		}
		var attempt statsGroup
		attempt.add(intervals)
		elapsed := attempt.total().ElapsedUS
		e.ElapsedUS = &elapsed
		stages[e.Stage].add(intervals)
		if actors[e.Actor] == nil {
			actors[e.Actor] = &statsGroup{StatsGroup: rpc.StatsGroup{Key: e.Actor}}
		}
		actors[e.Actor].add(intervals)
		var source rpc.Source
		if e.Source != nil {
			source = *e.Source
		}
		if sources[source] == nil {
			sources[source] = &statsGroup{StatsGroup: rpc.StatsGroup{Source: e.Source}}
		}
		sources[source].add(intervals)
	}
	if report.ActiveUS != nil && report.Counts.Untimed > 0 {
		report.Coverage = "partial"
	}
	for _, key := range rpc.StatsStages {
		group := stages[key].total()
		report.Stages = append(report.Stages, group)
		report.OverlapUS += group.ElapsedUS
	}
	if report.ActiveUS != nil {
		report.OverlapUS -= *report.ActiveUS
	}
	report.Actors = make([]rpc.StatsGroup, 0, len(actors))
	for _, g := range actors {
		report.Actors = append(report.Actors, g.total())
	}
	slices.SortFunc(report.Actors, func(a, b rpc.StatsGroup) int { return cmp.Compare(a.Key, b.Key) })
	report.Sources = make([]rpc.StatsGroup, 0, len(sources))
	for _, g := range sources {
		report.Sources = append(report.Sources, g.total())
	}
	slices.SortFunc(report.Sources, func(a, b rpc.StatsGroup) int {
		if a.Source == nil {
			if b.Source == nil {
				return 0
			}
			return -1
		}
		if b.Source == nil {
			return 1
		}
		if c := cmp.Compare(a.Source.Revision, b.Source.Revision); c != 0 {
			return c
		}
		return cmp.Compare(a.Source.Digest, b.Source.Digest)
	})
	h.waits(report, clocks, start, end)
	report.Details = make([]rpc.StatsDetail, 0, len(h.events))
	for _, e := range h.events {
		report.Details = append(report.Details, e.StatsDetail)
	}
}
