package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"uuid"
)

type UsageTotals struct {
	Requests      int64    `json:"requests"`
	Gaps          int64    `json:"gaps"`
	Input         int64    `json:"input_tokens"`
	Output        int64    `json:"output_tokens"`
	KnownRequests int64    `json:"known_requests"`
	KnownInput    int64    `json:"known_input_tokens"`
	Cached        *int64   `json:"cached_input_tokens"`
	Uncached      *int64   `json:"uncached_input_tokens"`
	Share         *float64 `json:"cache_share"`
	Partial       bool     `json:"partial"`
}

func (t UsageTotals) ShareText() string {
	if t.Share == nil {
		return "unknown"
	}
	return fmt.Sprintf("%.2f%%", 100**t.Share)
}

type UsagePeak struct {
	WorkerID string `json:"worker_id"`
	SampleID string `json:"sample_id"`
	Input    int64  `json:"input_tokens"`
	Uncached *int64 `json:"uncached_input_tokens"`
}

type UsageGap struct {
	Reason string `json:"reason"`
	Count  int64  `json:"count"`
}

type UsageGroup struct {
	Name string `json:"name"`
	UsageTotals
}

type UsageGroups struct {
	Rows    []UsageGroup `json:"rows"`
	Omitted int64        `json:"omitted"`
}

type UsageSummary struct {
	Totals      UsageTotals `json:"totals"`
	Workers     int64       `json:"workers"`
	Peak        *UsagePeak  `json:"peak"`
	TopUncached []UsagePeak `json:"top_uncached"`
	Gaps        []UsageGap  `json:"gaps"`
	Actors      UsageGroups `json:"actors"`
	ByWorker    UsageGroups `json:"by_worker"`
	Tasks       UsageGroups `json:"tasks"`
	Stages      UsageGroups `json:"stages"`
	Excluded    UsageGroups `json:"excluded_workers"`
}

type UsageResult struct {
	SessionID string        `json:"session_id"`
	Usage     *UsageSummary `json:"usage"`
}

type UsageReader func(context.Context, string) (UsageResult, error)

func GetUsageSummary(ctx context.Context, endpoint, credential, session string) (UsageResult, error) {
	id, err := uuid.Parse(session)
	if err != nil {
		return UsageResult{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, "usage.summary", map[string]string{"session_id": session})
	if err != nil {
		return UsageResult{}, err
	}
	var result UsageResult
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || result.SessionID != id.String() || object(raw)["usage"] == nil {
		return UsageResult{}, ErrProtocol
	}
	if result.Usage != nil && !result.Usage.valid() {
		return UsageResult{}, ErrProtocol
	}
	return result, nil
}

func (summary UsageSummary) valid() bool {
	if !summary.Totals.valid() || len(summary.TopUncached) > 5 || len(summary.Gaps) > 9 {
		return false
	}
	for _, peak := range summary.TopUncached {
		if peak.Uncached == nil || !validTokens(peak.Uncached) {
			return false
		}
	}
	for _, groups := range []UsageGroups{summary.Actors, summary.ByWorker, summary.Tasks, summary.Stages, summary.Excluded} {
		if len(groups.Rows) > 20 || groups.Omitted < 0 {
			return false
		}
		for _, g := range groups.Rows {
			if !g.UsageTotals.valid() {
				return false
			}
		}
	}
	return true
}

func (t UsageTotals) valid() bool {
	if t.Requests < 0 || t.Gaps < 0 || t.Input < 0 || t.Output < 0 || t.KnownRequests < 0 || t.KnownRequests > t.Requests || t.KnownInput < 0 || t.KnownInput > t.Input || t.Partial != (t.Gaps > 0 || t.KnownRequests < t.Requests) {
		return false
	}
	if t.KnownRequests == 0 {
		return t.KnownInput == 0 && t.Cached == nil && t.Uncached == nil && t.Share == nil
	}
	if t.Cached == nil || t.Uncached == nil || *t.Cached < 0 || *t.Cached > t.KnownInput || *t.Uncached != t.KnownInput-*t.Cached {
		return false
	}
	if t.KnownInput == 0 {
		return t.Share == nil
	}
	return t.Share != nil && *t.Share == float64(*t.Cached)/float64(t.KnownInput)
}

func usageSummary(ctx context.Context, fields map[string]json.RawMessage, read UsageReader) (json.RawMessage, *Error) {
	session := querySessionID(fields)
	if session == "" || len(fields) != 1 {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if read == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	result, err := read(ctx, session)
	return queryResult(result, err)
}
