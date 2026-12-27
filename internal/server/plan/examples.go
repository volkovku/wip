package plan

import (
	"strings"

	"github.com/volkovku/wip/internal/rpc"
)

// A free-form section is a single literal example. Managed entries use
// distinct fences so headings, checkboxes and nested code stay inside them.
func parseExamples(body string) (Section, error) {
	section := Section{Title: "Examples"}
	line, _, _ := strings.Cut(body, "\n")
	if !strings.HasPrefix(line, "~~~") || strings.TrimLeft(line, "~") != "wip-example" {
		section.Freeform = true
		section.Examples = []rpc.Rule{{Text: body}}
		return section, nil
	}
	for body != "" {
		line, rest, ok := strings.Cut(body, "\n")
		fence, tagged := strings.CutSuffix(line, "wip-example")
		if !ok || !tagged || len(fence) < 3 || strings.Trim(fence, "~") != "" {
			return Section{}, rpc.ErrInvalidPlan
		}
		text, tail, closed := cutExample(rest, fence)
		if !closed || rpc.ValidateMarkdown(text) != nil {
			return Section{}, rpc.ErrInvalidPlan
		}
		section.Examples = append(section.Examples, rpc.Rule{Text: text})
		body = strings.TrimLeft(tail, "\n")
	}
	return section, nil
}

// A fence is a complete line. A prefix such as ~~~inner is literal text.
func cutExample(body, fence string) (string, string, bool) {
	rest := body
	for {
		line, tail, more := strings.Cut(rest, "\n")
		if line == fence && len(rest) < len(body) {
			return body[:len(body)-len(rest)-1], tail, true
		}
		if !more {
			return "", "", false
		}
		rest = tail
	}
}

func (section Section) Text() string {
	if len(section.Examples) == 0 {
		return section.Body
	}
	var text strings.Builder
	for i, entry := range section.Examples {
		if i != 0 {
			text.WriteString("\n\n")
		}
		text.WriteString(entry.Text)
	}
	return text.String()
}

func (section Section) Markdown() string {
	if len(section.Examples) == 0 || section.Freeform {
		return section.Text()
	}
	var doc strings.Builder
	for i, entry := range section.Examples {
		if i != 0 {
			doc.WriteString("\n\n")
		}
		length, run := 3, 0
		for _, ch := range entry.Text {
			if ch == '~' {
				run++
				length = max(length, run+1)
			} else {
				run = 0
			}
		}
		fence := strings.Repeat("~", length)
		doc.WriteString(fence + "wip-example\n")
		doc.WriteString(entry.Text)
		doc.WriteString("\n" + fence)
	}
	return doc.String()
}
