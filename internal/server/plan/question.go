package plan

import (
	"strings"

	"github.com/volkovku/wip/internal/rpc"
)

const recommendation = "[recommended]"

func parseQuestion(used ids, rest, body string) (rpc.Question, error) {
	number, prompt, _ := strings.Cut(rest, " ")
	id, err := used.claim(number)
	if err != nil {
		return rpc.Question{}, idIssue("Question", number, err)
	}
	q := rpc.Question{ID: id, Prompt: strings.TrimSpace(prompt)}
	invalid := rpc.PlanIssue{Location: "Question", Err: rpc.ErrInvalidPlan}
	if id > rpc.MaxQuestionID || len(used) > rpc.MaxQuestions || q.Prompt == "" || len(q.Prompt) > rpc.MaxPromptBytes {
		return q, invalid
	}
	for line := range strings.SplitSeq(strings.TrimRight(body, "\n \t"), "\n") {
		if !strings.HasPrefix(line, "- ") || len(q.Options) == rpc.MaxOptions {
			return q, invalid
		}
		label := strings.TrimSpace(line[2:])
		if label == recommendation || strings.HasPrefix(label, recommendation+" ") || strings.HasPrefix(label, recommendation+"\t") {
			if q.Recommended != 0 {
				return q, invalid
			}
			q.Recommended = len(q.Options) + 1
			label = strings.TrimSpace(strings.TrimPrefix(label, recommendation))
		}
		if label == "" || len(label) > rpc.MaxLabelBytes || strings.HasPrefix(label, recommendation) {
			return q, invalid
		}
		q.Options = append(q.Options, rpc.Option{ID: len(q.Options) + 1, Label: label})
	}
	if len(q.Options) < 2 {
		return q, invalid
	}
	return q, nil
}
