package rpc

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"
)

const MaxIssueBytes = 1 << 20

func IsIssueURL(value string) bool {
	u, err := url.Parse(strings.TrimSpace(value))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (issue Issue) validate() error {
	if len(issue.Value) > MaxIssueBytes {
		return errors.New("issue exceeds 1 MiB")
	}
	if !utf8.ValidString(issue.Value) {
		return errors.New("issue must be valid UTF-8")
	}
	if strings.TrimSpace(issue.Value) == "" {
		return errors.New("issue cannot be blank")
	}
	if !validIssueKind(issue.Kind) || (issue.Kind == "url" && !IsIssueURL(issue.Value)) {
		return errors.New("invalid issue kind or URL")
	}
	return nil
}

type Issue struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

type StartParams struct {
	ProjectID   string `json:"project_id"`
	Issue       Issue  `json:"issue"`
	Branch      string `json:"branch"`
	WorkingTree string `json:"working_tree"`
}

type StartResult struct {
	SessionID string `json:"session_id"`
	ProjectID string `json:"project_id"`
}

// SessionStarter returns the encoded result only after the transaction commits.
type SessionStarter func(context.Context, StartParams, time.Time) (json.RawMessage, error)

func StartSession(ctx context.Context, endpoint, credential string, params StartParams) (StartResult, error) {
	if err := params.Issue.validate(); err != nil {
		return StartResult{}, err
	}
	for _, value := range []string{params.ProjectID, params.Branch, params.WorkingTree} {
		if !utf8.ValidString(value) {
			return StartResult{}, errors.New("session metadata must be valid UTF-8")
		}
	}
	raw, err := call(ctx, endpoint, credential, "session.start", params)
	if err != nil {
		return StartResult{}, err
	}
	fields := object(raw)
	var result StartResult
	if len(fields) != 2 || fields["session_id"] == nil || fields["project_id"] == nil ||
		json.Unmarshal(raw, &result) != nil || result.ProjectID != params.ProjectID {
		return StartResult{}, ErrProtocol
	}
	id, err := uuid.Parse(result.SessionID)
	if err != nil || id.String() != result.SessionID {
		return StartResult{}, ErrProtocol
	}
	return result, nil
}

func sessionStart(ctx context.Context, fields map[string]json.RawMessage, start SessionStarter, started time.Time, id json.RawMessage) (json.RawMessage, *Error) {
	issue := object(fields["issue"])
	var params StartParams
	if len(fields) != 4 || len(issue) != 2 ||
		!nonblank(fields["project_id"], &params.ProjectID) || !validProjectID(params.ProjectID) ||
		!nonblank(fields["branch"], &params.Branch) ||
		!nonblank(fields["working_tree"], &params.WorkingTree) ||
		!nonblank(issue["value"], &params.Issue.Value) ||
		!nonblank(issue["kind"], &params.Issue.Kind) || params.Issue.validate() != nil {
		return nil, &Error{CodeInvalidParams, "Invalid params"}
	}
	if !statusFits(params) {
		return nil, &Error{CodeInvalidParams, "Session status exceeds 8 MiB"}
	}
	if start == nil {
		return nil, &Error{CodeMethodNotFound, "Method not found"}
	}
	// Every generated UUID has the same encoded width. Measure the actual escaped project before starting a transaction.
	preview, err := json.Marshal(StartResult{SessionID: uuid.UUID{}.String(), ProjectID: params.ProjectID})
	if err != nil {
		return nil, &Error{CodeInternalError, "Could not encode session"}
	}
	if !ResultFits(id, preview) {
		return nil, nil
	}
	result, err := start(ctx, params, started)
	if err != nil {
		return nil, &Error{CodeInternalError, "Could not store session"}
	}
	return result, nil
}

func nonblank(raw json.RawMessage, dst *string) bool {
	return jsonv2.Unmarshal(raw, dst) == nil && strings.TrimSpace(*dst) != ""
}

// SQLite length stops at NUL and trim removes ASCII spaces before the project check.
func validProjectID(id string) bool {
	return strings.TrimSpace(id) != "" && !strings.HasPrefix(strings.TrimLeft(id, " "), "\x00")
}
