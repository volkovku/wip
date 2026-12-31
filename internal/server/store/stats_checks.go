package store

import (
	"strings"

	"github.com/volkovku/wip/internal/rpc"
)

// Keep the checkpoint in force at each invalidation. The first run accepts
// reports written before its checkpoint. Returning to an old digest requires
// evidence after the switch, as in taskCheckSources.
type statsCheckRun struct {
	source          rpc.Source
	event, boundary int64
	seen            map[string]bool
}

// sourceRun follows complete effective pairs, including reports before the
// first checkpoint. The boundary is the last event on a different pair,
// even when the new checkpoint returns to an earlier digest.
type statsSessionRun struct {
	source                              rpc.Source
	event, boundary                     int64
	pending                             map[int64]bool
	marked                              bool
	lastCorrection, lastFinalCorrection int64
}

func (run *statsSessionRun) advance(event int64, source rpc.Source) {
	if run.source != source {
		run.boundary = run.event
		run.source = source
	}
	run.event = event
}

type statsChecks struct {
	runs     map[int64]*statsCheckRun
	session  map[int64]*statsSessionRun
	reopened map[int64]int64
	items    map[retryKey][]*statsEvent
}

func newStatsChecks() statsChecks {
	return statsChecks{session: map[int64]*statsSessionRun{}, runs: map[int64]*statsCheckRun{}, reopened: map[int64]int64{}, items: map[retryKey][]*statsEvent{}}
}

func (checks statsChecks) sessionRun(revision int64) *statsSessionRun {
	run := checks.session[revision]
	if run == nil {
		run = &statsSessionRun{pending: map[int64]bool{}}
		checks.session[revision] = run
	}
	return run
}

func (checks statsChecks) checkpoint(event *statsEvent) {
	source := event.checkpoint
	if strings.TrimSpace(source.Digest) == "" {
		return
	}
	run := checks.runs[event.Revision]
	if run == nil {
		run = &statsCheckRun{seen: map[string]bool{}}
		checks.runs[event.Revision] = run
	}
	if source.Digest != run.source.Digest {
		run.boundary = run.event
		if run.seen[source.Digest] {
			run.boundary = event.EventID
		}
		run.seen[source.Digest] = true
		run.source = source
	}
	run.event = event.EventID
	checks.sessionRun(event.Revision).advance(event.EventID, source)
}

// A correction anchors later reports until the corresponding review decision
// unless a verified checkpoint already makes the anchor persistent.
func (checks statsChecks) correction(event *statsEvent) {
	run := checks.sessionRun(event.Revision)
	run.lastCorrection = event.EventID
	if event.TaskID == 0 {
		run.lastFinalCorrection = event.EventID
	}
	if event.Outcome == "passed" && event.Source != nil {
		run.advance(event.EventID, *event.Source)
		run.pending[event.TaskID] = true
	}
}

func (checks statsChecks) decision(event *statsEvent) {
	run := checks.sessionRun(event.Revision)
	delete(run.pending, event.TaskID)
	if event.Kind == "session-review" && event.Source != nil {
		run.advance(event.EventID, *event.Source)
	}
}

// A partial report can be visible without advancing the source. A conflicting
// digest is late only if an anchor was active when the report arrived.
func (checks statsChecks) sessionReport(event *statsEvent) *rpc.Source {
	run := checks.sessionRun(event.Revision)
	if strings.Trim(event.digest, " ") == "" || run.marked && strings.TrimSpace(event.digest) == "" {
		return nil
	}
	if checks.runs[event.Revision] != nil || len(run.pending) != 0 {
		if event.digest != run.source.Digest || event.base.Valid && event.base.String != run.source.Revision {
			event.lateDigest = event.digest
			return nil
		}
	}
	// Legacy sourceRun uses SQLite trim, which strips plain spaces only.
	if strings.Trim(event.base.String, " ") == "" || run.marked && strings.TrimSpace(event.base.String) == "" {
		return nil
	}
	source := rpc.Source{Revision: event.base.String, Digest: event.digest}
	run.advance(event.EventID, source)
	return &source
}

// Check identity is independent of which testing round supplied the result.
// Criterion reports use the stable criterion ID even after renaming.
func (e *statsEvent) checkKey() retryKey {
	return retryKey{statsScope: statsScope{e.Revision, e.TaskID}, kind: e.Kind, name: e.key().name, criterion: e.criterion}
}

func (checks statsChecks) record(event *statsEvent) {
	key := event.checkKey()
	checks.items[key] = append(checks.items[key], event)
}

func (checks statsChecks) invalidate(event *statsEvent) *statsEvent {
	task := checks.runs[event.Revision]
	after := checks.reopened[event.TaskID]
	var source rpc.Source
	var boundary int64
	if task != nil {
		source, boundary = task.source, task.boundary
		if event.Kind == "session-verify" {
			run := checks.session[event.Revision]
			source, boundary = run.source, run.boundary
			boundary = max(boundary, run.lastFinalCorrection)
			if run.marked {
				boundary = max(boundary, run.lastCorrection)
			}
		}
	}
	// Without a verified checkpoint, validation always takes the last
	// report. An explicit late invalidation searches its own digest only.
	late := task != nil && strings.Trim(event.digest, " ") != "" && event.digest != source.Digest
	if !late {
		after = max(after, boundary)
	}
	items := checks.items[event.checkKey()]
	for i := len(items) - 1; i >= 0; i-- {
		item := items[i]
		if item.EventID <= after {
			break
		}
		if late && item.digest != event.digest {
			continue
		}
		if task != nil && !late {
			// Session summaries show partial reports as well as complete ones.
			// Task checks require the complete verified pair for this run.
			if event.Kind == "session-verify" {
				if item.lateDigest != "" && (!checks.session[event.Revision].marked || strings.TrimSpace(item.digest) != "") {
					continue
				}
			} else if item.Source == nil || *item.Source != source {
				continue
			}
		}
		if item.InvalidatedBy != 0 {
			return nil
		}
		return item
	}
	return nil
}
