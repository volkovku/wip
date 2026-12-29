package dashboard

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/volkovku/wip/internal/server/libre"
	"github.com/volkovku/wip/internal/server/plan"
	"github.com/volkovku/wip/internal/server/store"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Only prose participates in the provider request. Retain the original
// spelling, spacing and order of each literal in the local preview.
const pathPrefix = `(?:[a-zA-Z]:[\\/]|[.~]*[/\\]|[\pL\pN_.-]+(?:'[\pL\pN_.-]+)*[/\\])`

// Anchor each line independently, even when the previous match consumed its
// newline. Recognize adjacent quoted paths as one literal run.
const quotedPaths = `(?:^|[^\pL\pN_'"])(?:"[^"\r\n]*[/\\][^"\r\n]*"|'[^'\r\n]*[/\\][^'\r\n]*')+`

var literal = regexp.MustCompile(
	`(?m)(?i:[a-z][a-z0-9+.-]*://|mailto:|data:)[^\s<>"]+` +
		`|` + quotedPaths +
		`|` + pathPrefix + `[^\s<>"]*` +
		`|[\pL\pN_-]+(?:\.[\pL\pN_-]+)+` +
		`|(?:(?:^|[\s(\[{])--?|#)[\pL\pN_-]+` +
		`|[\pL\pN_-]*[0-9_][\pL\pN_-]*` +
		`|\n+`)

type prose struct {
	fields []*string
	parts  [][]string
	words  []*string
	used   int
}

// Prefer a sentence boundary, then a word boundary, then a complete rune.
func cutProse(s string, limit int) int {
	for !utf8.RuneStart(s[limit]) {
		limit--
	}
	sentence, space := 0, 0
	for i, r := range s[:limit] {
		if unicode.IsSpace(r) && i > 0 {
			space = i
			prev, _ := utf8.DecodeLastRuneInString(s[:i])
			if strings.ContainsRune(".!?。！？", prev) {
				sentence = i
			}
		}
	}
	if sentence > 0 {
		return sentence
	}
	if space > 0 {
		return space
	}
	return limit
}

func (p *prose) add(field *string) {
	if *field == "" {
		return
	}
	var pieces []string
	var pending []int
	addText := func(s string) {
		trimmed := strings.TrimSpace(s)
		if strings.IndexFunc(trimmed, unicode.IsLetter) == -1 {
			pieces = append(pieces, s)
			return
		}
		start := strings.Index(s, trimmed)
		pieces = append(pieces, s[:start])
		tail := s[start+len(trimmed):]
		for {
			available := maxQueryBytes - p.used
			if p.used > 0 {
				available -= 2
			}
			if len(trimmed) <= available {
				p.used = maxQueryBytes - available + len(trimmed)
				break
			}
			p.used = 0
			if len(trimmed) <= maxQueryBytes || available < 1024 {
				continue
			}
			cut := cutProse(trimmed, available)
			pending = append(pending, len(pieces))
			pieces = append(pieces, trimmed[:cut])
			rest := strings.TrimLeftFunc(trimmed[cut:], unicode.IsSpace)
			pieces = append(pieces, trimmed[cut:len(trimmed)-len(rest)])
			trimmed = rest
		}
		pending = append(pending, len(pieces))
		pieces = append(pieces, trimmed, tail)
	}
	split := func(s string) {
		offset := 0
		for _, span := range literal.FindAllStringIndex(s, -1) {
			addText(s[offset:span[0]])
			pieces = append(pieces, s[span[0]:span[1]])
			offset = span[1]
		}
		addText(s[offset:])
	}
	// Markdown code spans can contain shorter backtick runs. Use source
	// ranges from the parser so none of the enclosed text leaves the server.
	body := *field
	doc := goldmark.DefaultParser().Parse(text.NewReader([]byte(body)))
	offset := 0
	ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		start, end, ok := codeRange(node, body)
		if !ok {
			return ast.WalkContinue, nil
		}
		if start < offset || end < start || end > len(body) {
			// Keep an ambiguous range local rather than exposing code.
			pieces = append(pieces, body[offset:])
			offset = len(body)
			return ast.WalkStop, nil
		}
		split(body[offset:start])
		pieces = append(pieces, body[start:end])
		offset = end
		return ast.WalkSkipChildren, nil
	})
	split(body[offset:])
	for _, index := range pending {
		p.words = append(p.words, &pieces[index])
	}
	p.fields = append(p.fields, field)
	p.parts = append(p.parts, pieces)
}

func codeRange(node ast.Node, body string) (int, int, bool) {
	switch node.Kind() {
	case ast.KindCodeSpan:
		if node.FirstChild() == nil {
			return 0, 0, false
		}
		start := node.FirstChild().(*ast.Text).Segment.Start
		end := node.LastChild().(*ast.Text).Segment.Stop
		// Goldmark can trim a space at each end of an inline span.
		start = strings.LastIndexByte(body[:start], '`')
		end += strings.IndexByte(body[end:], '`') + 1
		for start > 0 && body[start-1] == '`' {
			start--
		}
		for end < len(body) && body[end] == '`' {
			end++
		}
		return start, end, true
	case ast.KindCodeBlock, ast.KindFencedCodeBlock:
		lines := node.Lines()
		if lines.Len() == 0 {
			if fence, ok := node.(*ast.FencedCodeBlock); ok && fence.Info != nil {
				info := fence.Info.Segment
				return info.Start, info.Stop, true
			}
			return 0, 0, false
		}
		start := strings.LastIndexByte(body[:lines.At(0).Start], '\n') + 1
		end := lines.At(lines.Len() - 1).Stop
		if node.Kind() == ast.KindFencedCodeBlock && start > 0 {
			// Include the opener and its info string. A closing marker
			// contains no prose, and an implicit close has no marker at all.
			start = strings.LastIndexByte(body[:start-1], '\n') + 1
		}
		return start, end, true
	default:
		return 0, 0, false
	}
}

func (d *Dashboard) translatePlan(ctx context.Context, view *plan.View, target string) error {
	var p prose
	p.add(&view.Goal)
	p.add(&view.Reason)
	p.add(&view.Context)
	p.add(&view.Unmapped)
	sections := func(items []plan.Section) {
		for i := range items {
			if items[i].Title != "Examples" && items[i].Title != "Checks" {
				p.add(&items[i].Body)
			}
		}
	}
	sections(view.Shared)
	for i := range view.Questions {
		q := &view.Questions[i]
		p.add(&q.Prompt)
		for j := range q.Options {
			p.add(&q.Options[j].Label)
		}
	}
	for i := range view.Tasks {
		task := &view.Tasks[i]
		p.add(&task.Summary)
		p.add(&task.Details)
		sections(task.Sections)
	}
	if d.provider == "" {
		return errors.New("invalid translation provider")
	}
	if len(p.words) == 0 {
		return nil
	}
	source, err := json.Marshal([]any{view.Definition, view.Reason})
	if err != nil {
		return err
	}
	key := store.TranslationKey{SessionID: view.SessionID, Revision: view.Revision, Source: sha256.Sum256(source), From: "auto", To: target, Provider: d.provider, Format: 1}
	if d.provider == localProvider {
		key.From = "en"
		if target == "en" {
			key.From = "ru"
		}
		// Keep the model identity in sync with scripts/libretranslate.lock.
		key.Model = "LibreTranslate-1.11.0/Argos-1.12.1/models-1.9"
		// Earlier local entries can contain sentences truncated by the engine.
		key.Format = 2
	}
	words := make([]string, len(p.words))
	for i, s := range p.words {
		words[i] = *s
	}
	result, err := d.sharedTranslation(ctx, key, words)
	if err != nil {
		return err
	}
	for i, word := range result {
		*p.words[i] = word
	}
	for i, field := range p.fields {
		*field = strings.Join(p.parts[i], "")
	}
	return nil
}

func completeTranslation(result []string, count int) bool {
	if len(result) != count {
		return false
	}
	total := 0
	for _, part := range result {
		total += len(part)
		if total > 8<<20 || strings.TrimSpace(part) == "" {
			return false
		}
	}
	return true
}

func (d *Dashboard) fetchTranslation(ctx context.Context, target string, words []string) ([]string, error) {
	const maxBatches = 64
	if d.provider == localProvider {
		size := 0
		for _, word := range words {
			size += len(word) + 2
		}
		if size > maxBatches*(maxQueryBytes+2) {
			return nil, errors.New("translation limit reached")
		}
		return libre.Translate(ctx, target, words)
	}
	var result []string
	total := 0
	for n := 0; len(words) > 0; n++ {
		if n == maxBatches || ctx.Err() != nil {
			return nil, errors.New("translation limit reached")
		}
		var batch strings.Builder
		count := 0
		for _, word := range words {
			if count > 0 {
				if batch.Len()+2+len(word) > maxQueryBytes {
					break
				}
				batch.WriteString("\n\n")
			}
			batch.WriteString(word)
			count++
		}
		translated, err := d.russian(ctx, batch.String())
		if err != nil {
			return nil, err
		}
		total += len(translated)
		parts := strings.Split(translated, "\n\n")
		if total > 8<<20 || !completeTranslation(parts, count) {
			return nil, errors.New("incomplete translation")
		}
		result = append(result, parts...)
		words = words[count:]
	}
	return result, nil
}
