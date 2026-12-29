package plan

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

var legacyItem = regexp.MustCompile(`^ {0,3}-[ \t]+\[([ xX])\][ \t]+(.+)$`)

func legacyTasks(body string, context *strings.Builder, criteria *int) ([]Task, error) {
	doc := goldmark.DefaultParser().Parse(text.NewReader([]byte(body)))
	var tasks []Task
	var previous ast.Node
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
				mapDetails(&tasks[len(tasks)-1], previous, body, start, offset, criteria)
			} else if strings.TrimSpace(body[:offset]) != "" {
				if context.Len() > 0 {
					context.WriteString("\n\n")
				}
				context.WriteString(strings.Trim(body[:offset], "\n"))
			}
			tasks = append(tasks, Task{ID: int64(len(tasks) + 1), Summary: strings.TrimSpace(match[2]), ImportedClosed: match[1] != " "})
			start = offset + end
			previous = item
		}
	}
	if len(tasks) == 0 {
		return nil, rpc.ErrInvalidPlan
	}
	mapDetails(&tasks[len(tasks)-1], previous, body, start, len(body), criteria)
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

func legacy(parts []heading) (Definition, error) {
	def := Definition{Goal: parts[0].title, Legacy: true}
	var context strings.Builder
	context.WriteString(parts[0].body)
	var sections []heading
	var criteria int
	for i := 1; i < len(parts); i++ {
		part := parts[i]
		kind, _, numbered := strings.Cut(strings.ReplaceAll(part.title, "\t", " "), " ")
		if part.level == 1 || part.level == 2 && (kind == "Question" || kind == "Task" && numbered) {
			return Definition{}, rpc.ErrInvalidPlan
		}
		var body strings.Builder
		body.WriteString(part.body)
		for i+1 < len(parts) && parts[i+1].level > 2 {
			i++
			body.WriteString("\n\n" + parts[i].raw + "\n" + parts[i].body)
		}
		part.body = strings.Trim(body.String(), "\n")
		if part.level == 2 && (part.title == "Implementation" || part.title == "Ordered implementation") {
			if len(def.Tasks) > 0 {
				return Definition{}, rpc.PlanIssue{Location: part.title, Err: rpc.ErrInvalidPlan}
			}
			tasks, err := legacyTasks(part.body, &context, &criteria)
			if err != nil {
				return Definition{}, rpc.PlanIssue{Location: part.title, Err: err}
			}
			def.Tasks = tasks
		} else {
			sections = append(sections, part)
		}
	}
	if len(def.Tasks) == 0 {
		return Definition{}, rpc.ErrInvalidPlan
	}
	var requirements int
	var unmapped []string
	var sharedChecks []string
	for _, part := range sections {
		switch strings.ToLower(part.title) {
		case "constraints", "shared constraints", "requirements", "shared requirements":
			if strings.TrimSpace(part.body) != "" && validBody(part.body, false) && !strings.Contains(part.body, "\n### ") {
				requirements++
				def.Shared = append(def.Shared, Section{Title: fmt.Sprintf("Requirement %d", requirements), Body: part.body})
				continue
			}
		case "checks", "required checks", "session checks":
			if names, ok := checkNames(part.body); ok && validBody(part.body, true) {
				sharedChecks = append(sharedChecks, names...)
				continue
			}
			return Definition{}, rpc.PlanIssue{Location: "Checks", Err: rpc.ErrInvalidPlan}
		case "acceptance criteria", "criteria", "acceptance criteria and examples":
			if strings.TrimSpace(part.body) == "" {
				continue
			}
			entries, ok := checkEntries(part.body)
			if !ok || !validBody(part.body, true) {
				if standaloneExamples(part.body) {
					if context.Len() > 0 {
						context.WriteString("\n\n")
					}
					context.WriteString(part.raw + "\n" + part.body)
					continue
				}
				unmapped = append(unmapped, fencedText(part.body))
				continue
			}
			for _, entry := range entries {
				name := entry.name
				owner, body, found := strings.Cut(name, ":")
				id, err := strconv.Atoi(strings.TrimPrefix(owner, "Task "))
				if !found || !strings.HasPrefix(owner, "Task ") || err != nil || id < 1 || id > len(def.Tasks) || strings.TrimSpace(body) == "" {
					if strings.Contains(entry.source, "\n") {
						unmapped = append(unmapped, entry.source)
					} else {
						unmapped = append(unmapped, "- "+name)
					}
					continue
				}
				criteria++
				task := &def.Tasks[id-1]
				task.Sections = append(task.Sections, Section{Title: fmt.Sprintf("Criterion %d", criteria), Body: strings.TrimSpace(body)})
			}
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
	if context.Len() > 0 {
		def.Context = fencedText(context.String())
	}
	if len(sharedChecks) > 0 {
		def.Shared = append(def.Shared, Section{Title: "Checks", Body: "- " + strings.Join(sharedChecks, "\n- ")})
	}
	def.Unmapped = strings.Join(unmapped, "\n")
	return def, nil
}

// Only top-level detail bullets can declare obligations. Fenced examples,
// nested checklists and unrecognized instructions remain literal text.
func mapDetails(task *Task, parent ast.Node, body string, start, end int, criteria *int) {
	var checks []string
	var details strings.Builder
	for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
		list, ok := node.(*ast.List)
		if !ok {
			continue
		}
		for item := list.FirstChild(); item != nil; item = item.NextSibling() {
			child := item.FirstChild()
			if child == nil || child.Lines().Len() != 1 || child.NextSibling() != nil {
				continue
			}
			line := child.Lines().At(0)
			label, value, ok := strings.Cut(body[line.Start:line.Stop], ":")
			value = strings.TrimSpace(value)
			if !ok || value == "" || (label != "Criterion" && label != "Check") {
				continue
			}
			if label == "Check" {
				checks = append(checks, value)
			} else {
				(*criteria)++
				task.Sections = append(task.Sections, Section{Title: fmt.Sprintf("Criterion %d", *criteria), Body: value})
			}
			offset := strings.LastIndexByte(body[:line.Start], '\n') + 1
			details.WriteString(body[start:offset])
			start = line.Stop
			if start < len(body) && body[start] == '\n' {
				start++
			}
		}
	}
	details.WriteString(body[start:end])
	task.Details = strings.Trim(details.String(), "\n")
	if task.Details != "" {
		task.Details = fencedText(task.Details)
	}
	if len(checks) > 0 {
		task.Sections = append(task.Sections, Section{Title: "Checks", Body: "- " + strings.Join(checks, "\n- ")})
	}
}
