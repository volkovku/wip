package plan

import (
	"slices"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/yuin/goldmark/ast"
)

// Older imports store complex criteria in a literal text fence. Parse its
// contents with Goldmark so headings and bullets inside examples stay inert.
type criterionBlock struct {
	parts   []heading
	wrapped bool
	items   []criterionEntry
}

type criterionEntry struct {
	group, start, end int
	headings          []string
	value             string
}

func (entry criterionEntry) size() int {
	size := len(entry.value)
	for _, heading := range entry.headings {
		size += len(heading) + 1
	}
	return size
}

func (entry criterionEntry) text() string {
	if len(entry.headings) == 0 {
		return entry.value
	}
	var text strings.Builder
	text.Grow(entry.size())
	for _, heading := range entry.headings {
		text.WriteString(heading)
		text.WriteByte('\n')
	}
	text.WriteString(entry.value)
	return text.String()
}

func (def Definition) UnmappedItems() ([]rpc.UnmappedItem, error) {
	var items []rpc.UnmappedItem
	// A heading may apply to thousands of bullets. Bound expansion before
	// copying the heading. The RPC envelope check also accounts for escaping.
	remaining := 8 << 20
	for _, block := range criterionBlocks(def.Unmapped) {
		for _, entry := range block.entries() {
			remaining -= entry.size()
			if remaining < 0 {
				return nil, rpc.ErrPlanTooLarge
			}
			items = append(items, rpc.UnmappedItem{Item: len(items) + 1, Text: entry.text()})
		}
	}
	if len(items) == 0 && def.Unmapped != "" {
		items = append(items, rpc.UnmappedItem{Item: 1, Text: def.Unmapped})
	}
	return items, nil
}

func (def *Definition) TakeUnmappedItem(number int64) (string, error) {
	blocks := criterionBlocks(def.Unmapped)
	var total int
	for i := range blocks {
		blocks[i].items = blocks[i].entries()
		total += len(blocks[i].items)
	}
	if total == 0 && number == 1 && def.Unmapped != "" {
		body := def.Unmapped
		def.Unmapped = ""
		return fencedText(body), nil
	}
	for i, block := range blocks {
		entries := block.items
		if number > int64(len(entries)) {
			number -= int64(len(entries))
			continue
		}
		selected := entries[number-1]
		block.remove(selected)
		// Once a list is gone its preamble would look like a prose criterion.
		// Preserve the preamble and its heading as literal plan context.
		part := &block.parts[selected.group]
		if part.body != "" && !slices.ContainsFunc(entries, func(entry criterionEntry) bool {
			return entry.group == selected.group && entry.start != selected.start
		}) {
			literal := part.body
			if selected.group != 0 {
				literal = part.raw + "\n" + literal
			}
			def.keepLiteral(literal)
			part.body = ""
		}
		var remaining []string
		for j, current := range blocks {
			source := current.source()
			if source == "" {
				continue
			}
			if j == i && len(entries) == 1 || len(current.items) == 0 {
				if current.wrapped {
					def.appendContext(source)
				} else {
					def.keepLiteral(source)
				}
			} else {
				remaining = append(remaining, source)
			}
		}
		def.Unmapped = strings.Join(remaining, "\n")
		// Removing the list marker can expose a heading, a nested checkbox or
		// an unfinished fence. Keep these literal inside the criterion section.
		body := selected.text()
		parts := headings("# Goal\n" + body + "\n\n## End")
		if len(parts) != 2 || parts[0].body != body || !validBody(body, false) {
			body = fencedText(body)
		}
		return body, nil
	}
	return "", rpc.ErrUnmappedItemNotFound
}

func (def *Definition) keepLiteral(value string) {
	def.appendContext(fencedText(value))
}

func (def *Definition) appendContext(value string) {
	if def.Context != "" {
		def.Context += "\n\n"
	}
	def.Context += value
}

func examplesOnly(doc ast.Node) bool {
	if doc.FirstChild() == nil {
		return false
	}
	for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
		if node.Kind() != ast.KindFencedCodeBlock {
			return false
		}
	}
	return true
}

func standaloneExamples(source string) bool {
	parts := headings("# Goal\n" + source)
	found := false
	for _, part := range parts {
		if strings.TrimSpace(part.body) == "" {
			continue
		}
		doc, _ := listItems(part.body)
		if !examplesOnly(doc) {
			return false
		}
		found = true
	}
	return found
}

func criterionBlocks(source string) []criterionBlock {
	var blocks []criterionBlock
	add := func(body string, wrapped bool) {
		if body == "" {
			return
		}
		parts := headings("# Goal\n" + body)
		if len(parts) == 0 {
			parts = []heading{{body: body}}
		}
		blocks = append(blocks, criterionBlock{parts: parts, wrapped: wrapped})
	}
	// Only a top-level text fence matching the legacy encoder is a wrapper.
	// Other fences, including examples inside a list, remain literal Markdown.
	if strings.Contains(source, "````text\n") {
		doc, _ := listItems(source)
		offset := 0
		for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
			code, ok := node.(*ast.FencedCodeBlock)
			if !ok || code.Info == nil || code.Lines().Len() == 0 {
				continue
			}
			info := code.Info.Segment
			if source[info.Start:info.Stop] != "text" {
				continue
			}
			start := strings.LastIndexByte(source[:info.Start], '\n') + 1
			begin := code.Lines().At(0).Start
			end := code.Lines().At(code.Lines().Len() - 1).Stop
			close, _, _ := strings.Cut(source[end:], "\n")
			body := strings.TrimSuffix(source[begin:end], "\n")
			if source[start:end+len(close)] != fencedText(body) {
				continue
			}
			add(strings.Trim(source[offset:start], "\n"), false)
			add(body, true)
			offset = end + len(close)
		}
		source = strings.Trim(source[offset:], "\n")
	}
	add(source, false)
	return blocks
}

func (block criterionBlock) entries() []criterionEntry {
	var result []criterionEntry
	var groups []heading
	for i, part := range block.parts {
		if i > 0 {
			for len(groups) > 0 && groups[len(groups)-1].level >= part.level {
				groups = groups[:len(groups)-1]
			}
			groups = append(groups, part)
		}
		// Keep only references to the original heading text. Repeated parent
		// headings are expanded after the budget check or for one assignment.
		titles := make([]string, len(groups))
		for j, group := range groups {
			titles[j] = group.title
		}
		doc, starts := listItems(part.body)
		if len(starts) == 0 {
			if strings.TrimSpace(part.body) != "" && !examplesOnly(doc) {
				result = append(result, criterionEntry{i, 0, len(part.body), titles, part.body})
			}
			continue
		}
		starts = append(starts, len(part.body))
		var j int
		for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
			list, ok := node.(*ast.List)
			if !ok {
				continue
			}
			for range list.ChildCount() {
				start, end := starts[j], starts[j+1]
				j++
				body := strings.TrimRight(part.body[start:end], "\n")
				marker := strings.IndexByte(body, list.Marker)
				if marker < 0 {
					continue
				}
				value := criterionText(checkEntry{source: body, prefix: body[:marker+1]})
				if strings.TrimSpace(value) == "" {
					value = strings.TrimSpace(body)
				}
				result = append(result, criterionEntry{i, start, end, titles, value})
			}
		}
	}
	return result
}

func (block criterionBlock) remove(selected criterionEntry) {
	part := &block.parts[selected.group]
	before, after := part.body[:selected.start], part.body[selected.end:]
	// Only item 1 can interrupt a paragraph. If the first item followed
	// prose, leave a paragraph break before the next ordered marker.
	if before != "" && after != "" && !strings.HasSuffix(before, "\n\n") &&
		!slices.ContainsFunc(block.items, func(entry criterionEntry) bool {
			return entry.group == selected.group && entry.start < selected.start
		}) {
		before += "\n"
	}
	part.body = strings.Trim(before+after, "\n")
}

func (block criterionBlock) source() string {
	var parts []string
	for i, part := range block.parts {
		if i == 0 {
			if part.body != "" {
				parts = append(parts, part.body)
			}
			continue
		}
		if part.body == "" && (i+1 == len(block.parts) || block.parts[i+1].level <= part.level) {
			continue
		}
		parts = append(parts, strings.TrimRight(part.raw+"\n"+part.body, "\n"))
	}
	body := strings.Join(parts, "\n\n")
	if body != "" && block.wrapped {
		return fencedText(body)
	}
	return body
}

func criterionText(entry checkEntry) string {
	body := strings.TrimPrefix(entry.source, entry.prefix)
	trimmed := strings.TrimLeft(body, " \t")
	indent := len(entry.source) - len(trimmed)
	lines := strings.Split(trimmed, "\n")
	for i := 1; i < len(lines); i++ {
		line := lines[i]
		remove := min(indent, len(line)-len(strings.TrimLeft(line, " \t")))
		lines[i] = line[remove:]
	}
	return strings.Join(lines, "\n")
}
