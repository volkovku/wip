package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"time"
	"uuid"
)

var ErrStaleSource = errors.New("review source does not match the current source")

type Source struct {
	Revision string `json:"source_revision"`
	Digest   string `json:"source_digest"`
}
type ReviewReport struct {
	Delivery       string   `json:"delivery,omitempty"`
	SourceRevision *string  `json:"source_revision,omitempty"`
	SourceDigest   *string  `json:"source_digest,omitempty"`
	Reporter       string   `json:"reporter"`
	Revision       int64    `json:"revision"`
	Decision       string   `json:"decision"`
	Findings       []string `json:"findings"`
}
type ReviewParams struct {
	SessionID    string        `json:"session_id"`
	Report       *ReviewReport `json:"report"`
	InvocationID int64         `json:"-"`
}
type ReviewResult struct {
	StartResult
	Revision int64  `json:"revision"`
	EventID  int64  `json:"event_id"`
	Decision string `json:"decision"`
	Reporter string `json:"reporter"`
}

type ReviewWriter func(context.Context, ReviewParams, time.Time, json.RawMessage) (json.RawMessage, error)

func ParseReview(raw []byte) (*ReviewReport, error) {
	var report ReviewReport
	if jsonv2.Unmarshal(raw, &report, jsonv2.RejectUnknownMembers(true)) != nil || !ValidActor(report.Reporter) || report.Revision <= 0 || report.Findings == nil || !validReviewDecision(report.Decision, report.Findings) {
		return nil, ErrProtocol
	}
	fields := object(raw)
	if fields["delivery"] != nil && !ValidActor(report.Delivery) {
		return nil, ErrProtocol
	}
	if fields["source_revision"] != nil || fields["source_digest"] != nil {
		if report.SourceRevision == nil || report.SourceDigest == nil || !checkpointText(*report.SourceRevision) || !checkpointText(*report.SourceDigest) {
			return nil, ErrProtocol
		}
	}
	return &report, nil
}

func validReviewDecision(decision string, findings []string) bool {
	if decision != "approved" && decision != "changes_requested" || decision == "changes_requested" && len(findings) == 0 {
		return false
	}
	for _, finding := range findings {
		if validatePlanText(finding, "finding") != nil {
			return false
		}
	}
	return true
}

func ReviewSession(ctx context.Context, endpoint, credential string, params ReviewParams) (ReviewResult, error) {
	session, err := uuid.Parse(params.SessionID)
	if err != nil || params.Report == nil {
		return ReviewResult{}, ErrProtocol
	}
	raw, err := call(ctx, endpoint, credential, "session.review", params)
	if err != nil {
		return ReviewResult{}, err
	}
	var result ReviewResult
	if jsonv2.Unmarshal(raw, &result, jsonv2.RejectUnknownMembers(true)) != nil || result.SessionID != session.String() || !validProjectID(result.ProjectID) || result.Revision != params.Report.Revision || result.EventID <= 0 || result.Reporter != params.Report.Reporter || result.Decision != params.Report.Decision {
		return ReviewResult{}, ErrProtocol
	}
	return result, nil
}

func sessionReview(ctx context.Context, fields map[string]json.RawMessage, write ReviewWriter, started time.Time, id json.RawMessage, invocation int64) (json.RawMessage, *Error) {
	session := querySessionID(fields)
	report, err := ParseReview(fields["report"])
	if session == "" || len(fields) != 2 || err != nil {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if write == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	return stepResult(write(ctx, ReviewParams{SessionID: session, Report: report, InvocationID: invocation}, started, id))
}
