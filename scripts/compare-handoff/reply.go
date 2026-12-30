package main

import (
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
	"uuid"
)

type trial struct {
	namedSteps                       bool
	id, root, initial, testingDigest string
	lookupVersion                    int64
}

func (run *trial) validate(p position, row observation) error {
	var result any
	switch row.command {
	case lookup:
		result = &rpc.TaskDetail{}
	case history:
		result = &rpc.History{}
	case checkpoint:
		result = &rpc.CheckpointResult{}
	default:
		result = &rpc.SessionContext{}
	}
	if field := shape("reply", row.reply, reflect.TypeOf(result).Elem()); field != "" {
		return p.fail(field, "missing or invalid field")
	}
	obj := row.reply.(fields)
	if field := run.identity(obj); field != "" {
		return p.fail(field, "inconsistent fixture identity")
	}
	data, err := json.Marshal(obj)
	if err != nil || jsonv2.Unmarshal(data, result) != nil {
		return p.fail("reply", "invalid result")
	}
	var field string
	switch reply := result.(type) {
	case *rpc.SessionContext:
		field = run.context(p, row, reply, obj)
	case *rpc.TaskDetail:
		field = run.detail(reply)
	case *rpc.CheckpointResult:
		if row.digest != liveDigest(p) {
			return p.fail("live_digest", "unexpected fixture digest")
		}
		field = run.checkpoint(p, obj, reply)
	case *rpc.History:
		field = run.history(obj, reply)
	}
	if field != "" {
		return p.fail(field, "invalid observation")
	}
	if row.digest != liveDigest(p) {
		return p.fail("live_digest", "unexpected fixture digest")
	}
	return nil
}

func validDigest(value string) bool {
	_, err := hex.DecodeString(value)
	return len(value) == 64 && err == nil && value == strings.ToLower(value)
}

func (run *trial) identity(obj fields) string {
	if obj["project_id"] != "reader" {
		return "reply.project_id"
	}
	if run.id == "" {
		id, err := uuid.Parse(obj["session_id"].(string))
		if err != nil || id.String() != obj["session_id"] {
			return "reply.session_id"
		}
		run.id = id.String()
		root := obj["working_tree"].(string)
		if !filepath.IsAbs(root) || filepath.Base(root) != "reader" || filepath.Clean(root) != root {
			return "reply.working_tree"
		}
		run.root = filepath.Dir(root)
	}
	if obj["session_id"] != run.id {
		return "reply.session_id"
	}
	obj["session_id"] = "fixture"
	return ""
}

func (run *trial) detail(reply *rpc.TaskDetail) string {
	if reply.TaskID != 3 {
		return "reply.task_id"
	}
	if reply.Summary != taskSummary(3) {
		return "reply.summary"
	}
	if reply.ReviewTask || reply.ReviewSuperseded || reply.ReviewID != 0 || reply.Finding != 0 || reply.ReviewTarget != 0 || reply.ReviewAttempt != nil || reply.Delivery != nil || reply.TaskReview != nil || len(reply.Corrections) != 0 {
		return "reply.review_task"
	}
	if reply.BlockReason != nil || len(reply.UnmetPrerequisites) != 0 {
		return "reply.unmet_prerequisites"
	}
	if len(reply.SharedRequirements) != 0 || len(reply.Requirements) != 0 || len(reply.Criteria) != 0 || reply.Examples != nil || reply.Handoff != nil || len(reply.LatestReports) != 0 {
		return "reply.requirements"
	}
	if reply.Version != run.lookupVersion {
		return "reply.version"
	}
	if reply.Revision == nil || *reply.Revision != 1 {
		return "reply.revision"
	}
	if reply.Approval == nil || *reply.Approval != "approved" {
		return "reply.approval"
	}
	if reply.Details != "Append Page 3.\n"+strings.Repeat("Keep the preceding pages in order. ", 700) {
		return "reply.details"
	}
	if reply.Claim != nil || reply.Status != "open" {
		return "reply.claim"
	}
	if reply.Checks == nil || *reply.Checks != "- Page 3" {
		return "reply.checks"
	}
	if reply.SessionChecks == nil || *reply.SessionChecks != "- Pages\n- Layout" {
		return "reply.session_checks"
	}
	return ""
}

func (run *trial) snapshot(obj fields, path string) string {
	if obj["base_commit"] != "reader-start" {
		return path + ".base_commit"
	}
	if obj["revision"] != json.Number("1") {
		return path + ".revision"
	}
	if !validDigest(stringField(obj, "verified_digest")) {
		return path + ".verified_digest"
	}
	if run.initial == "" {
		run.initial = stringField(obj, "verified_digest")
	}
	for _, key := range []string{"initial_snapshot", "verified_snapshot"} {
		suffix := stringField(obj, "verified_digest")
		if key == "initial_snapshot" {
			suffix = run.initial
		}
		if obj[key] != filepath.Join(run.root, suffix) {
			return path + "." + key
		}
		obj[key] = "fixture/" + suffix
	}
	return ""
}

func stringField(obj fields, key string) string {
	value, _ := obj[key].(string)
	return value
}

func (run *trial) destination(obj fields, key, path string) string {
	if obj[key] != filepath.Join(run.root, "destination") {
		return path + "." + key
	}
	obj[key] = "fixture/destination"
	return ""
}

func (run *trial) checkpoint(p position, obj fields, reply *rpc.CheckpointResult) string {
	if reply.EventID != checkpointID(p) {
		return "reply.event_id"
	}
	if reply.Report == nil {
		return "reply.report"
	}
	if reply.EventID == 35 && run.testingDigest == "" {
		run.testingDigest = reply.Report.VerifiedDigest
	}
	if field := run.checkpointReport(reply.EventID, reply.Report, obj["report"].(fields), "reply.report"); field != "" {
		return field
	}
	if reply.EventID < 49 {
		if reply.LatestReview != nil || reply.ReviewSuperseded {
			return "reply.latest_review"
		}
		return ""
	}
	review := reply.LatestReview
	if review == nil {
		return "reply.latest_review"
	}
	if review.Revision != 1 || review.Reporter != "review" || review.SourceRevision == nil || *review.SourceRevision != "reader-start" {
		return "reply.latest_review"
	}
	if review.SourceDigest == nil || *review.SourceDigest != checkpointDigest(49) && reply.EventID != 67 {
		return "reply.latest_review.source_digest"
	}
	if reply.ReviewSuperseded != (p.row == 25 || p.row == 27 || p.row == 29) {
		return "reply.review_superseded"
	}
	if reply.EventID == 67 {
		if *review.SourceDigest != checkpointDigest(67) {
			return "reply.latest_review.source_digest"
		}
		if review.Decision != "approved" || len(review.Findings) != 0 {
			return "reply.latest_review.decision"
		}
		return run.destination(obj["latest_review"].(fields), "delivery", "reply.latest_review")
	}
	if review.Decision != "changes_requested" || review.Delivery != "" || !slices.Equal(review.Findings, []string{"Replace draft title", "Append index"}) {
		return "reply.latest_review.decision"
	}
	return ""
}

func (run *trial) history(obj fields, reply *rpc.History) string {
	if reply.Commands != nil || reply.TaskID != nil || len(reply.Events) != 82 {
		return "reply.events"
	}
	for i, event := range reply.Events {
		path := fmt.Sprintf("reply.events[%d]", i)
		raw := obj["events"].([]any)[i].(fields)
		if event.ID != int64(i+1) {
			return path + ".event_id"
		}
		if event.InvocationID <= 0 {
			return path + ".invocation_id"
		}
		if field := historySelector(event); field != "" {
			return path + "." + field
		}
		if !timestamp(raw, "recorded_at") {
			return path + ".recorded_at"
		}
		if field := run.historyPayload(event, raw); field != "" {
			return path + "." + field
		}
	}
	return ""
}

// A checkpoint read in save observes the previous checkpoint, before the
// new source is recorded. The next context must select that new event.
func checkpointID(p position) int64 {
	if p.phase == "A" {
		switch {
		case p.row < 5:
			return 4
		case p.row < 10:
			return 8
		case p.row < 16:
			return 14
		case p.row < 21:
			return 20
		case p.row < 26:
			return 26
		default:
			return 32
		}
	}
	switch {
	case p.row < 8:
		return 35
	case p.row < 17:
		return 41
	case p.row < 26:
		return 49
	case p.row < 30:
		return 63
	default:
		return 67
	}
}

// Each save carries all earlier evidence forward. The same chain is
// recorded in the checkpoint reads and the final history.
func (run *trial) checkpointReport(id int64, report *rpc.CheckpointReport, raw fields, path string) string {
	refs := []string{
		"Page check event 7", "Page check event 13", "Page check event 19",
		"Page check event 25", "Page check event 31", "Pages event 40, step 11",
		"Pages 40, Layout 47", "Decision 56 finding 2 event 62 step 18",
		"Decision 56 finding 1 event 66 step 19",
	}
	saves := map[int64]struct {
		previous int64
		next     string
		count    int
	}{
		4:  {0, "Start page 1", 0},
		8:  {4, "Close Page 1", 1},
		14: {8, "Close Page 2", 2},
		20: {14, "Close Page 3", 3},
		26: {20, "Close Page 4", 4},
		32: {26, "Close Page 5", 5},
		35: {32, "Start final testing", 5},
		41: {35, "Resume Layout", 6},
		49: {41, "Review", 7},
		63: {49, "Completed finding 2", 8},
		67: {63, "Completed finding 1", 9},
	}
	want := saves[id]
	if report.IfEventID != want.previous {
		return path + ".if_event_id"
	}
	if report.NextAction != want.next {
		return path + ".next_action"
	}
	if !slices.Equal(report.CheckRefs, refs[:want.count]) {
		return path + ".check_refs"
	}
	if report.Reporter != "tdd" {
		return path + ".reporter"
	}
	if report.VerifiedDigest != checkpointDigest(id) {
		return path + ".verified_digest"
	}
	if report.Blocker != "" {
		return path + ".blocker"
	}
	if report.TaskID != 0 || report.TaskSnapshot != "" {
		return path + ".task_id"
	}
	if len(report.Environment) != 0 {
		return path + ".environment"
	}
	return run.snapshot(raw, path)
}
