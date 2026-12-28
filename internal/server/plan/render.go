package plan

import (
	"encoding/json"
	"fmt"
	"html/template"
	"strings"

	"github.com/volkovku/wip/internal/rpc"
)

const closure = "Closed by import from a legacy checkbox without check reports."

// A closing marker keeps literal trailing hashes in the heading text.
func headingText(value string) string {
	if strings.HasSuffix(value, "#") {
		return value + " #"
	}
	return value
}

func (def Definition) Markdown(revision rpc.PlanRevision) string {
	var md strings.Builder
	if len(def.Tasks) == 0 {
		md.WriteString(emptyExport)
	}
	fmt.Fprintf(&md, "<!-- wip: revision %d, approval %s", revision.Revision, revision.Approval)
	if revision.ActiveRevision != 0 {
		fmt.Fprintf(&md, ", active revision %d", revision.ActiveRevision)
	}
	fmt.Fprintf(&md, " -->\n\n# %s\n", headingText(def.Goal))
	body := func(value string) {
		if value != "" {
			fmt.Fprintf(&md, "%s\n", value)
		}
	}
	body(def.Context)
	if def.Unmapped != "" {
		md.WriteString("\n## Unmapped criteria\n")
		body(def.Unmapped)
	}
	for _, section := range def.Shared {
		fmt.Fprintf(&md, "\n## %s\n", section.Title)
		body(section.Markdown())
	}
	for _, task := range def.Tasks {
		fmt.Fprintf(&md, "\n## Task %d %s\n", task.ID, headingText(task.Summary))
		if task.ImportedClosed {
			fmt.Fprintf(&md, "<!-- %s -->\n", closure)
		}
		body(task.Details)
		if len(task.Requires) > 0 {
			md.WriteString("\n### Requires\n")
			for _, id := range task.Requires {
				fmt.Fprintf(&md, "- %d\n", id)
			}
		}
		for _, section := range task.Sections {
			fmt.Fprintf(&md, "\n### %s\n", section.Title)
			body(section.Markdown())
		}
	}
	return md.String()
}

func (def Definition) Render(revision rpc.PlanRevision, reason string) (string, string, error) {
	var html strings.Builder
	err := preview.Execute(&html, struct {
		Definition
		rpc.PlanRevision
		Reason string
	}{def, revision, reason})
	return def.Markdown(revision), html.String(), err
}

var preview = template.Must(template.New("plan").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>{{.Goal}}</title>
<style>
body { max-width: 52rem; margin: 3rem auto; padding: 0 1.5rem; color: #17283d; font: 1rem/1.6 system-ui, sans-serif; overflow-wrap: anywhere; }
header { border-bottom: 2px solid #29746b; }
section { margin: 2rem 0; border-top: 1px solid #cbd6db; }
pre { white-space: pre-wrap; font: inherit; }
pre.examples { white-space: pre; overflow-x: auto; font-family: monospace; }
h3 { color: #245c55; }
</style>
</head>
<body>
<header><h1>{{.Goal}}</h1><p>Revision {{.Revision}} · Approval {{.Approval}}{{with .ActiveRevision}} · Active revision {{.}}{{end}}</p>{{with .Reason}}<h2>Requested changes</h2><pre>{{.}}</pre>{{end}}</header>
{{with .Context}}<pre>{{.}}</pre>{{end}}
{{with .Unmapped}}<h2>Unmapped criteria</h2><p>Ask for explicit task IDs. Run plan-validate for numbered items, then use criterion-map with the reported revision before approval.</p><pre>{{.}}</pre>{{end}}
{{range .Shared}}<h2>{{.Title}}</h2><pre>{{.Body}}</pre>{{end}}
{{range .Tasks}}<section>
<h2>Task {{.ID}} {{.Summary}}</h2>
 {{if .ImportedClosed}}<p>Closed by import from a legacy checkbox without check reports.</p>{{end}}
{{with .Details}}<pre>{{.}}</pre>{{end}}
{{with .Requires}}<h3>Requires</h3><ul>{{range .}}<li>Task {{.}}</li>{{end}}</ul>{{end}}
{{range .Sections}}<h3>{{.Title}}</h3>{{if eq .Title "Examples"}}<pre class="examples"><span>{{.Text}}</span></pre>{{else}}<pre>{{.Body}}</pre>{{end}}{{end}}
</section>{{end}}
</body>
</html>
`))

// Both views must fit a normal CLI response with its quoted UUID and newline.
func (def Definition) CheckSize(revision rpc.PlanRevision, reason string) error {
	markdown, html, err := def.Render(revision, reason)
	if err != nil {
		return err
	}
	const id = `"00000000-0000-0000-0000-000000000000"`
	for _, view := range []any{rpc.PlanExportResult{PlanRevision: revision, Markdown: markdown}, rpc.PlanPreviewResult{PlanRevision: revision, HTML: html}} {
		raw, err := json.Marshal(view)
		if err != nil {
			return err
		}
		if !rpc.ResultFits(json.RawMessage(id), raw) {
			return rpc.ErrPlanTooLarge
		}
	}
	return nil
}
