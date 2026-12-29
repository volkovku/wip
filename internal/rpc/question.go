package rpc

import "strings"

const (
	MaxQuestionID  = 1<<53 - 1
	MaxQuestions   = 20
	MaxOptions     = 10
	MaxPromptBytes = 1024
	MaxLabelBytes  = 512
)

type Question struct {
	ID          int64    `json:"id"`
	Prompt      string   `json:"prompt"`
	Options     []Option `json:"options"`
	Recommended int      `json:"recommended,omitempty"`
}

type Option struct {
	ID    int    `json:"id"`
	Label string `json:"label"`
}

func validQuestions(questions []Question) bool {
	if len(questions) > MaxQuestions {
		return false
	}
	seen := map[int64]bool{}
	for _, q := range questions {
		if q.ID <= 0 || q.ID > MaxQuestionID || seen[q.ID] || !validQuestionText(q.Prompt, MaxPromptBytes) || len(q.Options) < 2 || len(q.Options) > MaxOptions || q.Recommended < 0 || q.Recommended > len(q.Options) {
			return false
		}
		seen[q.ID] = true
		for i, option := range q.Options {
			if option.ID != i+1 || !validQuestionText(option.Label, MaxLabelBytes) {
				return false
			}
		}
	}
	return true
}

func validQuestionText(value string, limit int) bool {
	return len(value) <= limit && strings.TrimSpace(value) == value && value != "" && !strings.ContainsAny(value, "\r\n") && safePlanText(value)
}

const (
	MaxAnswerBytes     = 2048
	MaxSubmissionBytes = 64 << 10
)

type Answer struct {
	QuestionID int64  `json:"question_id"`
	OptionID   int    `json:"option_id,omitempty"`
	Label      string `json:"label,omitempty"`
	Text       string `json:"text,omitempty"`
}

func ValidAnswerText(value string) bool {
	return len(value) <= MaxAnswerBytes && strings.TrimSpace(value) != "" && safePlanText(value)
}

func validAnswers(answers []Answer) bool {
	if len(answers) == 0 || len(answers) > MaxQuestions {
		return false
	}
	seen := map[int64]bool{}
	for _, a := range answers {
		if a.QuestionID <= 0 || a.QuestionID > MaxQuestionID || seen[a.QuestionID] {
			return false
		}
		seen[a.QuestionID] = true
		if a.OptionID == 0 {
			if a.Label != "" || !ValidAnswerText(a.Text) {
				return false
			}
		} else if a.OptionID < 0 || a.OptionID > MaxOptions || a.Text != "" || !validQuestionText(a.Label, MaxLabelBytes) {
			return false
		}
	}
	return true
}

func answersMatch(questions []Question, answers []Answer) bool {
	if answers == nil {
		return true
	}
	if !validAnswers(answers) || len(questions) != len(answers) {
		return false
	}
	for i, q := range questions {
		a := answers[i]
		if q.ID != a.QuestionID || a.OptionID > len(q.Options) || a.OptionID > 0 && a.Label != q.Options[a.OptionID-1].Label {
			return false
		}
	}
	return true
}
