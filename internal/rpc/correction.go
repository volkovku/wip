package rpc

import "encoding/json"

func (c Correction) valid() bool {
	return c.Finding > 0 && validatePlanText(c.Location, "location") == nil && validatePlanText(c.Trigger, "trigger") == nil && validatePlanText(c.Check, "check") == nil
}

func validCorrections(fields map[string]json.RawMessage, states []CorrectionState, revision *int64) bool {
	if fields["corrections"] == nil {
		return true
	}
	if revision == nil || len(states) == 0 {
		return false
	}
	var raw []json.RawMessage
	if json.Unmarshal(fields["corrections"], &raw) != nil {
		return false
	}
	seen := map[int64]bool{}
	for i, state := range states {
		if state.ReviewID <= 0 || state.ReviewID != states[0].ReviewID || seen[state.Finding] || !state.Correction.valid() || validatePlanText(state.Text, "finding") != nil {
			return false
		}
		seen[state.Finding] = true
		if latest := object(raw[i])["latest"]; latest != nil {
			report, err := ParseCheck(latest)
			if err != nil || report.Revision != *revision || report.Outcome == "invalidated" || report.SourceRevision == nil || report.SourceDigest == nil {
				return false
			}
		}
	}
	delete(fields, "corrections")
	return true
}

type Correction struct {
	Finding  int64  `json:"finding"`
	Location string `json:"location"`
	Trigger  string `json:"trigger"`
	Check    string `json:"check"`
}

type CorrectionBatch struct {
	Reporter    string       `json:"reporter"`
	Revision    int64        `json:"revision"`
	ReviewID    int64        `json:"review_id"`
	Corrections []Correction `json:"corrections"`
}

type CorrectionCheck struct {
	CheckReport
	ReviewID int64 `json:"review_id"`
	Finding  int64 `json:"finding"`
}

type CorrectionState struct {
	Correction
	ReviewID int64        `json:"review_id"`
	Text     string       `json:"text"`
	Latest   *CheckReport `json:"latest,omitempty"`
}
