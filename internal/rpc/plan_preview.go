package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"strings"
)

type PlanPreviewResult struct {
	PlanRevision
	HTML string `json:"html"`
}

func PreviewPlan(ctx context.Context, endpoint, credential string, selector PlanSelector) (PlanPreviewResult, error) {
	if !selector.valid() {
		return PlanPreviewResult{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, "plan.preview", selector)
	if err != nil {
		return PlanPreviewResult{}, err
	}
	var result PlanPreviewResult
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || !selector.matches(result.PlanRevision) || strings.TrimSpace(result.HTML) == "" {
		return PlanPreviewResult{}, ErrProtocol
	}
	return result, nil
}
func planPreview(ctx context.Context, fields map[string]json.RawMessage, read PlanReader) (json.RawMessage, *Error) {
	revision, _, html, rejection := readPlan(ctx, fields, read)
	if rejection != nil {
		return nil, rejection
	}
	return planResult(json.Marshal(PlanPreviewResult{revision, html}))
}
