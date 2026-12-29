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

type Definition struct {
	Questions     []rpc.Question `json:",omitempty"`
	Legacy        bool           `json:"-"`
	Goal, Context string
	Shared        []Section
	Unmapped      string `json:",omitempty"`
	Tasks         []Task
}
type Task struct {
	ImportedClosed   bool
	Requires         []int64 `json:"-"`
	ID               int64
	Summary, Details string
	Sections         []Section
}
type Section struct {
	Examples    []rpc.Rule `json:",omitempty"`
	Freeform    bool       `json:",omitempty"`
	Title, Body string
}

type heading struct {
	raw         string
	level       int
	title, body string
}

func headings(markdown string) []heading {
	if strings.HasPrefix(markdown, "<!-- wip: revision ") {
		line, tail, _ := strings.Cut(markdown, "\n")
		if strings.HasSuffix(line, " -->") {
			markdown = tail
		}
	}
	source := []byte(markdown)
	doc := goldmark.DefaultParser().Parse(text.NewReader(source))
	var result []heading
	start := 0
	for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
		h, ok := node.(*ast.Heading)
		if !ok {
			continue
		}
		if h.Lines().Len() != 1 {
			return nil
		}
		line := h.Lines().At(0)
		offset := strings.LastIndexByte(markdown[:line.Start], '\n') + 1
		if !strings.HasPrefix(strings.TrimSpace(markdown[offset:line.Start]), "#") {
			return nil
		}
		if len(result) == 0 {
			if strings.TrimSpace(markdown[:offset]) != "" {
				return nil
			}
		} else {
			result[len(result)-1].body = strings.Trim(markdown[start:offset], "\n")
		}
		start = line.Stop
		if end := strings.IndexByte(markdown[start:], '\n'); end >= 0 {
			start += end + 1
		} else {
			start = len(markdown)
		}
		result = append(result, heading{raw: strings.TrimRight(markdown[offset:start], "\n"), level: h.Level, title: strings.TrimSpace(markdown[line.Start:line.Stop])})
	}
	if len(result) > 0 {
		result[len(result)-1].body = strings.Trim(markdown[start:], "\n")
	}
	return result
}

type ids map[int64]bool

func (used ids) claim(raw string) (int64, error) {
	if strings.Trim(raw, "0123456789") != "" {
		return 0, rpc.ErrInvalidPlan
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, rpc.ErrInvalidPlan
	}
	if used[id] {
		return 0, rpc.ErrDuplicatePlanID
	}
	used[id] = true
	return id, nil
}

var checkbox = regexp.MustCompile(`^ {0,3}[-+*][ \t]+\[[ xX]\]([ \t]|$)`)

func validBody(body string, checks bool) bool {
	source := []byte(body)
	doc := goldmark.DefaultParser().Parse(text.NewReader(source))
	return validBlocks(doc, body, checks)
}

func validBlocks(doc ast.Node, body string, checks bool) bool {
	if checks {
		list, ok := doc.FirstChild().(*ast.List)
		if !ok || list.NextSibling() != nil {
			return false
		}
	}
	for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
		list, ok := node.(*ast.List)
		if !ok {
			continue
		}
		for item := list.FirstChild(); item != nil; item = item.NextSibling() {
			child := item.FirstChild()
			if child == nil && checks {
				return false
			}
			if child == nil || child.Lines().Len() == 0 {
				continue
			}
			line := child.Lines().At(0)
			start := strings.LastIndexByte(body[:line.Start], '\n') + 1
			if checkbox.MatchString(body[start:line.Stop]) {
				return false
			}
		}
	}
	return true
}

const emptyExport = "<!-- wip: no tasks -->\n"

// Name only recognized sections and numeric IDs. Headings can contain arbitrary input.
func sectionIssue(tasks []Task, kind string, err error) error {
	switch kind {
	case "Question", "Requires", "Checks", "Criterion", "Requirement", "Examples", "Unmapped":
	default:
		kind = "section"
	}
	if len(tasks) > 0 {
		kind = fmt.Sprintf("Task %d %s", tasks[len(tasks)-1].ID, kind)
	}
	return rpc.PlanIssue{Location: kind, Err: err}
}

func idIssue(kind, number string, err error) error {
	if err == rpc.ErrDuplicatePlanID {
		id, _ := strconv.ParseInt(number, 10, 64)
		kind = fmt.Sprintf("%s %d", kind, id)
	}
	return rpc.PlanIssue{Location: kind, Err: err}
}

func Parse(markdown string) (Definition, error) {
	empty := strings.HasPrefix(markdown, emptyExport)
	markdown = strings.TrimPrefix(markdown, emptyExport)
	parts := headings(strings.ReplaceAll(markdown, "\r\n", "\n"))
	if len(parts) == 0 || parts[0].level != 1 || parts[0].title == "" || !validBody(parts[0].body, false) {
		return Definition{}, rpc.PlanIssue{Location: "Goal", Err: rpc.ErrInvalidPlan}
	}
	for _, part := range parts[1:] {
		if part.level == 2 && (part.title == "Implementation" || part.title == "Ordered implementation") {
			return legacy(parts)
		}
	}
	plan := Definition{Goal: parts[0].title, Context: parts[0].body}
	tasks, requirements, criteria, questions := ids{}, ids{}, ids{}, ids{}
	seen := map[string]bool{}
	for _, part := range parts[1:] {
		kind, rest, _ := strings.Cut(strings.ReplaceAll(part.title, "\t", " "), " ")
		rest = strings.TrimSpace(rest)
		if kind == "Question" {
			if part.level != 2 || len(plan.Tasks) > 0 {
				return Definition{}, sectionIssue(plan.Tasks, kind, rpc.ErrInvalidPlan)
			}
			q, err := parseQuestion(questions, rest, part.body)
			if err != nil {
				return Definition{}, err
			}
			plan.Questions = append(plan.Questions, q)
			continue
		}
		if part.level == 2 && kind == "Task" {
			part.body = strings.TrimPrefix(part.body, "<!-- "+closure+" -->")
			part.body = strings.TrimPrefix(part.body, "\n")
			number, summary, _ := strings.Cut(rest, " ")
			id, err := tasks.claim(number)
			if err != nil {
				return Definition{}, idIssue(kind, number, err)
			}
			if strings.TrimSpace(summary) == "" || !validBody(part.body, false) {
				return Definition{}, rpc.PlanIssue{Location: fmt.Sprintf("Task %d", id), Err: rpc.ErrInvalidPlan}
			}
			plan.Tasks = append(plan.Tasks, Task{ID: id, Summary: strings.TrimSpace(summary), Details: part.body})
			seen = map[string]bool{}
			continue
		}
		local := len(plan.Tasks) > 0
		if part.level != 2 && !local || part.level != 3 && local || strings.TrimSpace(part.body) == "" || kind != "Examples" && !validBody(part.body, kind == "Checks") {
			return Definition{}, sectionIssue(plan.Tasks, kind, rpc.ErrInvalidPlan)
		}
		section := Section{Title: kind, Body: part.body}
		switch kind {
		case "Requires":
			if !local || rest != "" || seen[kind] || !validBody(part.body, true) {
				return Definition{}, sectionIssue(plan.Tasks, kind, rpc.ErrInvalidPlan)
			}
			seen[kind] = true
			task := &plan.Tasks[len(plan.Tasks)-1]
			names, ok := checkNames(part.body)
			if !ok {
				return Definition{}, sectionIssue(plan.Tasks, kind, rpc.ErrInvalidPlan)
			}
			required := ids{}
			for _, name := range names {
				id, err := required.claim(name)
				if err == rpc.ErrDuplicatePlanID {
					return Definition{}, sectionIssue(plan.Tasks, kind, rpc.ErrDuplicateDependency)
				}
				if err != nil {
					return Definition{}, sectionIssue(plan.Tasks, kind, err)
				}
				task.Requires = append(task.Requires, id)
			}
			continue
		case "Unmapped":
			if local || rest != "criteria" || plan.Unmapped != "" {
				return Definition{}, sectionIssue(plan.Tasks, kind, rpc.ErrInvalidPlan)
			}
			plan.Unmapped = part.body
			continue
		case "Requirement", "Criterion":
			used := requirements
			if kind == "Criterion" {
				if !local {
					return Definition{}, sectionIssue(plan.Tasks, kind, rpc.ErrInvalidPlan)
				}
				used = criteria
			}
			id, err := used.claim(rest)
			if err != nil {
				return Definition{}, idIssue(kind, rest, err)
			}
			section.Title = fmt.Sprintf("%s %d", kind, id)
		case "Examples", "Checks":
			if rest != "" || seen[kind] || kind == "Examples" && !local {
				return Definition{}, sectionIssue(plan.Tasks, kind, rpc.ErrInvalidPlan)
			}
			seen[kind] = true
			if kind == "Examples" {
				var err error
				section, err = parseExamples(part.body)
				if err != nil {
					return Definition{}, sectionIssue(plan.Tasks, kind, err)
				}
			}
		default:
			return Definition{}, sectionIssue(plan.Tasks, kind, rpc.ErrInvalidPlan)
		}
		if local {
			task := &plan.Tasks[len(plan.Tasks)-1]
			task.Sections = append(task.Sections, section)
		} else {
			plan.Shared = append(plan.Shared, section)
		}
	}
	if len(plan.Tasks) == 0 && len(plan.Questions) == 0 && !empty {
		return Definition{}, rpc.PlanIssue{Location: "Task", Err: rpc.ErrInvalidPlan}
	}
	return plan, nil
}
