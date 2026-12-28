package plan

import (
	"crypto/sha256"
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
	view := View{Definition: def, PlanRevision: revision, Reason: reason}
	html, err := view.HTML(false)
	return def.Markdown(revision), html, err
}

type View struct {
	Definition
	rpc.PlanRevision
	Reason  string
	Russian bool
}

// DecisionTag binds translation to the exact decision displayed by the
// preview. Rejection reasons may change without creating a new revision.
func (view View) DecisionTag() string {
	state := fmt.Sprintf("%s %d %d %s %s", view.SessionID, view.Revision, view.ActiveRevision, view.Approval, view.Reason)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(state)))
}

func (view View) Label(title string) string {
	if !view.Russian {
		return title
	}
	kind, number, _ := strings.Cut(title, " ")
	switch kind {
	case "Requirement":
		return "Требование " + number
	case "Criterion":
		return "Критерий " + number
	case "Examples":
		return "Примеры"
	case "Checks":
		return "Проверки"
	default:
		return title
	}
}

func (view View) HTML(dashboard bool) (string, error) {
	var html strings.Builder
	err := preview.Execute(&html, struct {
		View
		Dashboard bool
	}{view, dashboard})
	return html.String(), err
}

var preview = template.Must(template.New("plan").Parse(`<!doctype html>
<html lang="{{if .Russian}}ru{{else}}en{{end}}">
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
{{if .Dashboard}}<nav aria-label="Plan language">
<style>
nav { display: flex; flex-wrap: wrap; align-items: center; gap: .6rem; }
nav button { font: inherit; padding: .25rem .9rem; color: #245c55; background: white; border: 1px solid #29746b; border-radius: .4rem; cursor: pointer; }
nav button[aria-pressed="true"] { background: #245c55; color: white; }
nav button:focus-visible { outline: 3px solid #29746b; outline-offset: 3px; }
nav button:disabled { opacity: .7; cursor: wait; }
nav p { width: 100%; margin: 0; color: #435765; font-size: .9rem; }
</style>
<button type="button" id="original" aria-pressed="true">Original</button>
<button type="button" id="russian" data-revision="{{.Revision}}" data-decision="{{.DecisionTag}}" lang="ru" aria-pressed="false" disabled>Русский</button>
<span id="translation-status" role="status"></span>
<p>Selecting Russian sends plan text to Google Translate.</p>
<script src="/dashboard/translate.js" defer></script>
</nav>{{end}}<header><h1>{{.Goal}}</h1><p>Revision {{.Revision}} · Approval {{.Approval}}{{with .ActiveRevision}} · Active revision {{.}}{{end}}</p>{{with .Reason}}<h2>{{if $.Russian}}Запрошенные изменения{{else}}Requested changes{{end}}</h2><pre>{{.}}</pre>{{end}}</header>
{{with .Context}}<pre>{{.}}</pre>{{end}}
{{with .Unmapped}}<h2>Unmapped criteria</h2><p>Ask for explicit task IDs. Run plan-validate for numbered items, then use criterion-map with the reported revision before approval.</p><pre>{{.}}</pre>{{end}}
{{range .Shared}}<h2>{{$.Label .Title}}</h2><pre>{{.Body}}</pre>{{end}}
{{range .Tasks}}<section>
<h2>{{if $.Russian}}Задача{{else}}Task{{end}} {{.ID}} {{.Summary}}</h2>
 {{if .ImportedClosed}}<p>Closed by import from a legacy checkbox without check reports.</p>{{end}}
{{with .Details}}<pre>{{.}}</pre>{{end}}
{{with .Requires}}<h3>{{if $.Russian}}Требуется{{else}}Requires{{end}}</h3><ul>{{range .}}<li>{{if $.Russian}}Задача{{else}}Task{{end}} {{.}}</li>{{end}}</ul>{{end}}
{{range .Sections}}<h3>{{$.Label .Title}}</h3>{{if eq .Title "Examples"}}<pre class="examples"><span>{{.Text}}</span></pre>{{else}}<pre>{{.Body}}</pre>{{end}}{{end}}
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
