package plan

import (
	"maps"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

func CheckName(name string) string { return strings.Join(strings.Fields(name), " ") }

// RequiredChecks lists distinct report names in order of first appearance.
func RequiredChecks(sections []Section) []string {
	required := []string{}
	seen := map[string]bool{}
	for _, section := range sections {
		if section.Title == "Checks" {
			names, _ := checkNames(section.Body)
			for _, name := range names {
				if name != "" && !seen[name] {
					seen[name] = true
					required = append(required, name)
				}
			}
		}
	}
	return required
}

// Capture marker offsets when Goldmark opens each item. Its first child
// can start on a later line or be a container with no source lines.
type checkItems struct {
	parser.BlockParser
	starts []int
}

func (items *checkItems) Open(parent ast.Node, reader text.Reader, ctx parser.Context) (ast.Node, parser.State) {
	_, position := reader.Position()
	node, state := items.BlockParser.Open(parent, reader, ctx)
	if node != nil && parent.Parent().Kind() == ast.KindDocument {
		items.starts = append(items.starts, position.Start)
	}
	return node, state
}

// ChecksPassed applies the same matching rules to shared and task-local lists.
func ChecksPassed(body string, reports []rpc.CheckSummary) bool {
	_, _, state := FirstPendingCheck(body, reports)
	return state == ""
}

// FirstPendingCheck returns the first unmet item, counting positions in the
// original list. Source offsets preserve inline Markdown in names.
func FirstPendingCheck(body string, reports []rpc.CheckSummary) (int, string, string) {
	outcomes := map[string]string{}
	for _, report := range reports {
		if report.CriterionID == 0 {
			outcomes[CheckName(report.Name)] = report.Outcome
		}
	}
	names, ok := checkNames(body)
	if !ok {
		return 1, "", "missing"
	}
	for i, name := range names {
		state := outcomes[name]
		if name == "" || state == "passed" {
			continue
		}
		if state == "" {
			state = "missing"
		}
		return i + 1, name, state
	}
	return 0, "", ""
}

func checkNames(body string) ([]string, bool) {
	entries, ok := checkEntries(body)
	names := make([]string, len(entries))
	for i, item := range entries {
		names[i] = item.name
	}
	return names, ok
}

type checkEntry struct {
	source, prefix, name string
}

func listItems(body string) (ast.Node, []int) {
	items := &checkItems{BlockParser: parser.NewListItemParser()}
	p := goldmark.DefaultParser()
	p.AddOptions(parser.WithBlockParsers(util.Prioritized(items, 399)))
	doc := p.Parse(text.NewReader([]byte(body)))
	return doc, items.starts
}

func checkEntries(body string) ([]checkEntry, bool) {
	doc, starts := listItems(body)
	list, ok := doc.FirstChild().(*ast.List)
	if !ok || len(starts) != list.ChildCount() {
		return nil, false
	}
	starts = append(starts, len(body))
	entries := make([]checkEntry, 0, list.ChildCount())
	for i, start := range starts[:len(starts)-1] {
		line := strings.TrimRight(body[start:starts[i+1]], "\n")
		marker := strings.IndexByte(line, list.Marker)
		if marker < 0 {
			return nil, false
		}
		entries = append(entries, checkEntry{source: line, prefix: line[:marker+1], name: CheckName(line[marker+1:])})
	}
	return entries, true
}

// SameObligations compares the requirements, criteria and named checks for a retained task.
func SameObligations(before, after Task) bool {
	return SameRules(before.Sections, after.Sections)
}

// SameRules compares scope-specific obligations independently of display order.
func SameRules(before, after []Section) bool {
	return maps.Equal(obligations(before), obligations(after))
}

func obligations(sections []Section) map[string]string {
	rules := map[string]string{}
	for _, s := range sections {
		switch s.Title {
		case "Examples":
			continue
		case "Checks":
			names, ok := checkNames(s.Body)
			if !ok {
				rules[s.Title] = s.Body
			}
			for _, name := range names {
				if name != "" {
					rules["Check "+name] = ""
				}
			}
		default:
			rules[s.Title] = s.Body
		}
	}
	return rules
}
