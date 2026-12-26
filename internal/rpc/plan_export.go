package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"strings"
)

type PlanExportResult struct {
	PlanRevision
	Markdown string `json:"markdown"`
}

func ExportPlan(ctx context.Context, endpoint, credential string, selector PlanSelector) (PlanExportResult, error) {
	if !selector.valid() {
		return PlanExportResult{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, "plan.export", selector)
	if err != nil {
		return PlanExportResult{}, err
	}
	var result PlanExportResult
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !selector.matches(result.PlanRevision) || strings.TrimSpace(result.Markdown) == "" {
		return PlanExportResult{}, ErrProtocol
	}
	return result, nil
}
func planExport(ctx context.Context, fields map[string]json.RawMessage, read PlanReader) (json.RawMessage, *Error) {
	revision, markdown, _, rejection := readPlan(ctx, fields, read)
	if rejection != nil {
		return nil, rejection
	}
	return planResult(json.Marshal(PlanExportResult{revision, markdown}))
}
