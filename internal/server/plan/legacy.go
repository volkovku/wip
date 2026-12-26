package plan

import (
	"regexp"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

func legacy(parts []heading) (Definition, error) {
	def := Definition{Goal: parts[0].title, Legacy: true}
	var context strings.Builder
	context.WriteString(parts[0].body)
	skipping := false
	for i := 1; i < len(parts); i++ {
		part := parts[i]
		if part.level == 1 || part.level == 2 && strings.HasPrefix(strings.ReplaceAll(part.title, "\t", " "), "Task ") {
			return Definition{}, rpc.ErrInvalidPlan
		}
		if part.level == 2 {
			skipping = part.title == "Checkpoint"
		}
		if skipping {
			continue
		}
		if part.level == 2 && (part.title == "Implementation" || part.title == "Ordered implementation") {
			if len(def.Tasks) > 0 {
				return Definition{}, rpc.ErrInvalidPlan
			}
			var implementation strings.Builder
			implementation.WriteString(part.body)
			for i+1 < len(parts) && parts[i+1].level > 2 {
				i++
				implementation.WriteString("\n\n" + parts[i].raw + "\n" + parts[i].body)
			}
			tasks, err := legacyTasks(implementation.String(), &context)
			if err != nil {
				return Definition{}, err
			}
			def.Tasks = tasks
			continue
		}
		if context.Len() > 0 {
			context.WriteString("\n\n")
		}
		context.WriteString(part.raw)
		if part.body != "" {
			context.WriteString("\n" + part.body)
		}
	}
	if len(def.Tasks) == 0 {
		return Definition{}, rpc.ErrInvalidPlan
	}
	if context.Len() > 0 {
		def.Context = fencedText(context.String())
	}
	return def, nil
}

var legacyItem = regexp.MustCompile(`^ {0,3}-[ \t]+\[([ xX])\][ \t]+(.+)$`)

func legacyTasks(body string, context *strings.Builder) ([]Task, error) {
	doc := goldmark.DefaultParser().Parse(text.NewReader([]byte(body)))
	var tasks []Task
	start := 0
	for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
		list, ok := node.(*ast.List)
		if !ok {
			continue
		}
		for item := list.FirstChild(); item != nil; item = item.NextSibling() {
			child := item.FirstChild()
			if child == nil || child.Lines().Len() == 0 {
				return nil, rpc.ErrInvalidPlan
			}
			line := child.Lines().At(0)
			offset := strings.LastIndexByte(body[:line.Start], '\n') + 1
			end := strings.IndexByte(body[offset:], '\n')
			if end < 0 {
				end = len(body) - offset
			}
			match := legacyItem.FindStringSubmatch(body[offset : offset+end])
			if match == nil || strings.TrimSpace(match[2]) == "" {
				return nil, rpc.ErrInvalidPlan
			}
			if len(tasks) > 0 {
				tasks[len(tasks)-1].Details = strings.Trim(body[start:offset], "\n")
			} else if strings.TrimSpace(body[:offset]) != "" {
				if context.Len() > 0 {
					context.WriteString("\n\n")
				}
				context.WriteString(strings.Trim(body[:offset], "\n"))
			}
			tasks = append(tasks, Task{ID: int64(len(tasks) + 1), Summary: strings.TrimSpace(match[2]), ImportedClosed: match[1] != " "})
			start = offset + end
		}
	}
	if len(tasks) == 0 {
		return nil, rpc.ErrInvalidPlan
	}
	tasks[len(tasks)-1].Details = strings.Trim(body[start:], "\n")
	for i := range tasks {
		if tasks[i].Details != "" {
			tasks[i].Details = fencedText(tasks[i].Details)
		}
	}
	return tasks, nil
}

// Keep legacy details literal when removing the surrounding list changes Markdown nesting.
func fencedText(value string) string {
	longest := 3
	for _, run := range regexp.MustCompile("`+").FindAllString(value, -1) {
		longest = max(longest, len(run))
	}
	fence := strings.Repeat("`", longest+1)
	return fence + "text\n" + value + "\n" + fence
}
