package plan

import (
	"strings"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

func CheckName(name string) string { return strings.Join(strings.Fields(name), " ") }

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
// Use source offsets so inline Markdown stays part of the name.
func ChecksPassed(body string, reports []rpc.CheckSummary) bool {
	passed := map[string]bool{}
	for _, report := range reports {
		if report.Outcome == "passed" {
			passed[CheckName(report.Name)] = true
		}
	}
	items := &checkItems{BlockParser: parser.NewListItemParser()}
	p := goldmark.DefaultParser()
	p.AddOptions(parser.WithBlockParsers(util.Prioritized(items, 399)))
	doc := p.Parse(text.NewReader([]byte(body)))
	list, ok := doc.FirstChild().(*ast.List)
	if !ok || len(items.starts) != list.ChildCount() {
		return false
	}
	items.starts = append(items.starts, len(body))
	for i, start := range items.starts[:len(items.starts)-1] {
		line := strings.TrimSpace(body[start:items.starts[i+1]])
		marker := strings.IndexByte(line, list.Marker)
		if marker < 0 {
			return false
		}
		name := CheckName(line[marker+1:])
		if name != "" && !passed[name] {
			return false
		}
	}
	return true
}
