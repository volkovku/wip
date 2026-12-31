package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"uuid"
)

var ErrUsageNotFound = errors.New("usage sample not found")

type UsageSelector struct {
	SessionID string `json:"session_id"`
	Group     string `json:"group,omitempty"`
	Offset    int64  `json:"offset,omitempty"`
	Limit     int64  `json:"limit,omitempty"`
	WorkerID  string `json:"worker_id,omitempty"`
	SampleID  string `json:"sample_id,omitempty"`
}

type UsagePage struct {
	SessionID string        `json:"session_id"`
	Totals    *UsageTotals  `json:"totals"`
	Group     string        `json:"group,omitempty"`
	Offset    int64         `json:"offset"`
	Limit     int64         `json:"limit"`
	Omitted   int64         `json:"omitted"`
	Samples   []UsageReport `json:"samples,omitempty"`
	Groups    []UsageGroup  `json:"groups,omitempty"`
}

type UsageLister func(context.Context, UsageSelector) (UsagePage, error)

func (s UsageSelector) Valid() bool {
	if s.Offset < 0 || s.Limit < 1 || s.Limit > 100 {
		return false
	}
	switch s.Group {
	case "", "actor", "worker", "task", "stage", "excluded":
	default:
		return false
	}
	if s.WorkerID == "" && s.SampleID == "" {
		return true
	}
	return s.Group == "" && s.Offset == 0 && usageLabel.MatchString(s.WorkerID) && usageLabel.MatchString(s.SampleID)
}

func ListUsage(ctx context.Context, endpoint, credential string, selector UsageSelector) (UsagePage, error) {
	id, err := uuid.Parse(selector.SessionID)
	if err != nil || !selector.Valid() {
		return UsagePage{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, "usage.list", selector)
	if err != nil {
		return UsagePage{}, err
	}
	var page UsagePage
	if jsonv2.Unmarshal(raw, &page, jsonv2.RejectUnknownMembers(true)) != nil || page.SessionID != id.String() || page.Group != selector.Group || page.Offset != selector.Offset || page.Limit != selector.Limit || page.Omitted < 0 || page.Totals != nil && !page.Totals.valid() || int64(len(page.Groups)+len(page.Samples)) > page.Limit {
		return UsagePage{}, ErrProtocol
	}
	if page.Group == "" && len(page.Groups) > 0 || page.Group != "" && len(page.Samples) > 0 {
		return UsagePage{}, ErrProtocol
	}
	if selector.WorkerID != "" && (len(page.Samples) != 1 || page.Samples[0].WorkerID != selector.WorkerID || page.Samples[0].SampleID != selector.SampleID) {
		return UsagePage{}, ErrProtocol
	}
	for _, g := range page.Groups {
		if !g.UsageTotals.valid() {
			return UsagePage{}, ErrProtocol
		}
	}
	for _, r := range page.Samples {
		data, err := json.Marshal(r)
		if err != nil {
			return UsagePage{}, err
		}
		if _, err := ParseUsage(data); err != nil {
			return UsagePage{}, ErrProtocol
		}
	}
	return page, nil
}

func usageList(ctx context.Context, fields map[string]json.RawMessage, read UsageLister) (json.RawMessage, *Error) {
	invalid := &Error{CodeInvalidParams, "Invalid params"}
	s := UsageSelector{SessionID: querySessionID(fields), Limit: 20}
	if s.SessionID == "" {
		return nil, invalid
	}
	for key, value := range fields {
		var target any
		switch key {
		case "session_id":
			continue
		case "offset":
			target = &s.Offset
		case "limit":
			target = &s.Limit
		case "group":
			target = &s.Group
		case "worker_id":
			target = &s.WorkerID
		case "sample_id":
			target = &s.SampleID
		default:
			return nil, invalid
		}
		if string(value) == "null" || string(value) == `""` || jsonv2.Unmarshal(value, target) != nil {
			return nil, invalid
		}
	}
	if !s.Valid() {
		return nil, invalid
	}
	if read == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	result, err := read(ctx, s)
	if errors.Is(err, ErrUsageNotFound) {
		return nil, &Error{CodeUsageNotFound, err.Error()}
	}
	return queryResult(result, err)
}
