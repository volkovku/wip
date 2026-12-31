package store

import (
	"cmp"
	"slices"

	"github.com/volkovku/wip/internal/rpc"
)

// A wall instant is either active or belongs to the first recorded wait
// covering it. The final bucket catches idle gaps without a recorded cause.
func (h *statsHistory) waits(report *rpc.SessionStats, clocks *taskClocks, start, end int64) {
	const (
		work = iota
		pause
		blocker
		questions
		approval
		draft
		unknown
	)
	type change struct {
		at          int64
		kind, delta int
	}
	var points []change
	add := func(at int64, kind, delta int) {
		points = append(points, change{min(end, max(start, at)), kind, delta})
	}
	add(start, unknown, 1)
	add(end, unknown, -1)
	union := clocks.sessionUnion()
	last, running := union.intervals(clocks.global, true, func(a, b int64) { add(a, work, 1); add(b, work, -1) })
	if running && report.FinishedAt == nil {
		add(last, work, 1)
		add(end, work, -1)
	}
	for _, clock := range clocks.clocks {
		var dependency workClock
		dependency.attempt = clock.attempt
		for _, p := range clock.points {
			if p.dependency || p.steps != 0 {
				dependency.points = append(dependency.points, p)
			} else if p.blocks != 0 {
				add(p.at, blocker, p.blocks)
			}
		}
		// An unmet prerequisite only explains time while its dependent task
		// has a step. Future tasks do not turn all idle time into a block.
		if clock.recorded {
			last, running := dependency.selectIntervals(nil, true, true, func(a, b int64) { add(a, blocker, 1); add(b, blocker, -1) })
			if running {
				add(last, blocker, 1)
				add(end, blocker, -1)
			}
		}
	}
	var revision int64
	var pending int
	var blocked, drafting bool
	setPending := func(at int64, kind int) {
		if pending != 0 {
			add(at, pending, -1)
		}
		pending = kind
		if kind != 0 {
			add(at, kind, 1)
		}
	}
	for _, e := range h.events {
		switch e.Kind {
		case "session-paused":
			add(e.at, pause, 1)
		case "session-resumed":
			add(e.at, pause, -1)
		case "checkpoint-set":
			if e.blocker != blocked {
				blocked = e.blocker
				if blocked {
					add(e.at, blocker, 1)
				} else {
					add(e.at, blocker, -1)
				}
			}
		case "plan-answered", "plan-rejected", "plan-discarded", "plan-approved":
			if revision == e.Revision {
				setPending(e.at, 0)
			}
			if drafting && (e.Kind == "plan-discarded" || e.Kind == "plan-approved") {
				add(e.at, draft, -1)
				drafting = false
			}
			if blocked && e.Kind == "plan-approved" && e.draft {
				add(e.at, blocker, -1)
				blocked = false
			}
		default:
			if e.Revision <= revision || e.Kind == "testing-task-added" || e.Kind == "review-task-added" || e.Kind == "delivery-task-added" {
				continue
			}
			revision = e.Revision
			if e.draft && !drafting {
				drafting = true
				add(e.at, draft, 1)
			}
			if !e.draft && blocked {
				add(e.at, blocker, -1)
				blocked = false
			}
			if e.questions {
				setPending(e.at, questions)
			} else {
				setPending(e.at, approval)
			}
		}
	}
	slices.SortFunc(points, func(a, b change) int { return cmp.Compare(a.at, b.at) })
	var counts [unknown + 1]int
	var times [unknown + 1]int64
	at := start
	for _, p := range points {
		if p.at > at {
			for k, n := range counts {
				if n > 0 {
					times[k] += p.at - at
					break
				}
			}
			at = p.at
		}
		counts[p.kind] += p.delta
	}
	for i, key := range rpc.StatsWaits {
		report.Waits = append(report.Waits, rpc.StatsGroup{Key: key, ElapsedUS: times[i+1]})
	}
	report.NonWorkUS = report.WallUS - times[work]
	if report.ActiveUS != nil {
		report.OutsideUS = *report.ActiveUS - times[work]
	}
}
