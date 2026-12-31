package store

import (
	"context"
	"database/sql"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

type patchedCheckpoint struct {
	checkpoint *rpc.CheckpointResult
}

func PatchCheckpoint(db *sql.DB, now func() time.Time) rpc.CheckpointPatcher {
	return func(ctx context.Context, params rpc.CheckpointPatchParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "checkpoint-patch", "checkpoint-set", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			patch := params.Report
			view, _, err := loadWorkflowPlan(ctx, tx, params.SessionID)
			if err != nil {
				return nil, err
			}
			if view.Revision != patch.Revision {
				return nil, rpc.ErrStaleRevision
			}
			if view.Approval != "approved" {
				return nil, rpc.ErrApprovalRequired
			}
			previous, err := latestCheckpoint(ctx, tx, params.SessionID)
			if err != nil {
				return nil, err
			}
			if previous.EventID != patch.IfEventID || previous.Report == nil || previous.Report.Revision != patch.Revision {
				return nil, rpc.ErrStaleCheckpoint
			}
			report, err := mergeCheckpoint(previous.Report, patch)
			if err != nil {
				return nil, err
			}
			source, err := CurrentSource(ctx, tx, params.SessionID, report.Revision)
			if err != nil {
				return nil, err
			}
			if source != nil && patch.VerifiedDigest == nil && report.VerifiedDigest != "" && source.Digest != report.VerifiedDigest {
				return nil, rpc.ErrStaleSource
			}
			result, err := prepareCheckpoint(ctx, tx, scope, view, report, source)
			if err != nil {
				return nil, err
			}
			return patchedCheckpoint{result}, nil
		})
	}
}

func mergeCheckpoint(report *rpc.CheckpointReport, patch *rpc.CheckpointPatch) (*rpc.CheckpointReport, error) {
	report.Reporter = patch.Reporter
	report.IfEventID = patch.IfEventID
	for _, field := range []struct {
		raw    json.RawMessage
		target any
	}{
		{patch.VerifiedSnapshot, &report.VerifiedSnapshot}, {patch.VerifiedDigest, &report.VerifiedDigest},
		{patch.TaskID, &report.TaskID}, {patch.TaskSnapshot, &report.TaskSnapshot},
		{patch.NextAction, &report.NextAction}, {patch.Blocker, &report.Blocker},
	} {
		if field.raw != nil && jsonv2.Unmarshal(field.raw, field.target) != nil {
			return nil, rpc.ErrInvalidCheckpointPatch
		}
	}
	if patch.Environment != nil {
		report.Environment = nil
		if jsonv2.Unmarshal(patch.Environment, &report.Environment) != nil {
			return nil, rpc.ErrInvalidCheckpointPatch
		}
	}
	if patch.AppendCheckRefs != nil {
		var refs []string
		if jsonv2.Unmarshal(patch.AppendCheckRefs, &refs) != nil {
			return nil, rpc.ErrInvalidCheckpointPatch
		}
		seen := make(map[string]bool, len(report.CheckRefs))
		for _, ref := range report.CheckRefs {
			seen[ref] = true
		}
		for _, ref := range refs {
			if !seen[ref] {
				report.CheckRefs = append(report.CheckRefs, ref)
				seen[ref] = true
			}
		}
	}
	if (report.NextAction == "") == (report.Blocker == "") {
		return nil, rpc.ErrInvalidCheckpointPatch
	}
	data, err := json.Marshal(report)
	if err != nil {
		return nil, err
	}
	validated, err := rpc.ParseCheckpoint(data)
	if err != nil {
		return nil, rpc.ErrInvalidCheckpointPatch
	}
	return validated, nil
}
