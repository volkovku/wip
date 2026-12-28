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
}

type criterionEntry struct {
	group, start, end int
	prefix, value     string
}

func (entry criterionEntry) text() string {
	return entry.prefix + entry.value
}

func (def Definition) UnmappedItems() ([]rpc.UnmappedItem, error) {
	var items []rpc.UnmappedItem
	// A heading may apply to thousands of bullets. Bound expansion before
	// copying the heading. The RPC envelope check also accounts for escaping.
	remaining := 8 << 20
	for _, block := range criterionBlocks(def.Unmapped) {
		for _, entry := range block.entries() {
			remaining -= len(entry.prefix) + len(entry.value)
			if remaining < 0 {
				return nil, rpc.ErrPlanTooLarge
			}
			items = append(items, rpc.UnmappedItem{Item: len(items) + 1, Text: entry.text()})
		}
	}
	return items, nil
}

func (def *Definition) TakeUnmappedItem(number int64) (string, error) {
	blocks := criterionBlocks(def.Unmapped)
	for i, block := range blocks {
		entries := block.entries()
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
			if def.Context != "" {
				def.Context += "\n\n"
			}
			def.Context += fencedText(literal)
			part.body = ""
		}
		var remaining []string
		for j, current := range blocks {
			if j != i || len(entries) > 1 {
				remaining = append(remaining, current.source())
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

func criterionBlocks(source string) []criterionBlock {
	var blocks []criterionBlock
	for source != "" {
		body, tail, wrapped := nextUnmappedBlock(source)
		source = tail
		parts := headings("# Goal\n" + body)
		if len(parts) == 0 {
			parts = []heading{{body: body}}
		}
		blocks = append(blocks, criterionBlock{parts: parts, wrapped: wrapped})
	}
	return blocks
}

func nextUnmappedBlock(source string) (string, string, bool) {
	line, rest, _ := strings.Cut(source, "\n")
	fence := strings.TrimSuffix(line, "text")
	if len(fence) >= 4 && strings.Trim(fence, "`") == "" && line == fence+"text" {
		if body, tail, ok := strings.Cut(rest, "\n"+fence); ok {
			return body, strings.TrimPrefix(tail, "\n"), true
		}
	}
	if body, tail, ok := strings.Cut(source, "\n````"); ok {
		return body, "````" + tail, false
	}
	return source, "", false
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
		var prefix strings.Builder
		for _, group := range groups {
			prefix.WriteString(group.title + "\n")
		}
		doc, starts := listItems(part.body)
		if len(starts) == 0 {
			if strings.TrimSpace(part.body) != "" {
				result = append(result, criterionEntry{i, 0, len(part.body), prefix.String(), part.body})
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
				if value := criterionText(checkEntry{source: body, prefix: body[:marker+1]}); value != "" {
					result = append(result, criterionEntry{i, start, end, prefix.String(), value})
				}
			}
		}
	}
	return result
}

func (block criterionBlock) remove(selected criterionEntry) {
	part := &block.parts[selected.group]
	part.body = strings.Trim(part.body[:selected.start]+part.body[selected.end:], "\n")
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
