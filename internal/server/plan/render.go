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
	if len(def.Tasks) == 0 && len(def.Questions) == 0 {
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
	for _, q := range def.Questions {
		fmt.Fprintf(&md, "\n## Question %d %s\n", q.ID, headingText(q.Prompt))
		for _, option := range q.Options {
			md.WriteString("- ")
			if option.ID == q.Recommended {
				md.WriteString(recommendation + " ")
			}
			body(option.Label)
		}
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
	Answers  []rpc.Answer
	Progress map[int64]*TaskProgress
	Definition
	rpc.PlanRevision
	Reason     string
	Russian    bool
	CanApprove bool
	CanAnswer  bool
	Provider   string
}

// DecisionTag identifies the stored decision displayed by the
// preview. Rejection reasons may change without creating a new revision.
func (view View) DecisionTag() string {
	state := fmt.Sprintf("%s %d %d %s %s", view.SessionID, view.Revision, view.ActiveRevision, view.Approval, view.Reason)
	if len(view.Answers) > 0 {
		state += " answered"
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(state)))
}

// TranslationTag also binds consent to the displayed provider. An owner may
// change providers between requests without changing the original plan.
func (view View) TranslationTag() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(view.DecisionTag()+" "+view.Provider)))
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
{{if .Dashboard}}<meta name="viewport" content="width=device-width, initial-scale=1">
<link rel="stylesheet" href="/dashboard/tabler.min.css">
<link rel="stylesheet" href="/dashboard/style.css">
{{else}}<style>
body { max-width: 52rem; margin: 3rem auto; padding: 0 1.5rem; color: #17283d; font: 1rem/1.6 system-ui, sans-serif; overflow-wrap: anywhere; }
header { border-bottom: 2px solid #29746b; }
section { margin: 2rem 0; border-top: 1px solid #cbd6db; }
pre { white-space: pre-wrap; font: inherit; }
pre.examples { white-space: pre; overflow-x: auto; font-family: monospace; }
h3 { color: #245c55; }
</style>
{{end}}</head>
<body{{if .Dashboard}} class="wip-ui wip-plan container-fluid"{{end}}>
{{if .Dashboard}}<nav aria-label="Plan language">
  <div class="d-flex align-items-center gap-2 mb-3">
    <a href="/dashboard/">Projects</a> / <a href="/dashboard/session/{{.SessionID}}">Session</a>
  </div>
  <div class="card mb-3">
    <div class="card-body d-flex flex-wrap gap-3 justify-content-between align-items-center">
      <div>
        <div class="d-flex flex-wrap align-items-center gap-2">
          <button type="button" class="btn" id="original" aria-pressed="true">Original</button>
          <button type="button" class="btn" id="russian" data-provider="{{.Provider}}" data-revision="{{.Revision}}" data-decision="{{.TranslationTag}}" lang="ru" aria-pressed="false" disabled>Русский</button>
          <span id="translation-status" role="status"></span>
        </div>
        {{if eq .Provider "Google Translate"}}<p class="text-secondary mt-2 mb-0">Selecting Russian sends plan text to Google Translate unless a saved translation is available.</p>{{else if .Provider}}<p class="text-secondary mt-2 mb-0">LibreTranslate runs locally on this computer.</p>{{else}}<p class="text-secondary mt-2 mb-0">Translation unavailable. Check translation_provider in wip/config.json and restart the server.</p>{{end}}
      </div>
      {{if .CanApprove}}<div class="d-flex flex-wrap align-items-center gap-3" role="group" aria-label="Plan approval">
        <p class="mb-0">Session <code>{{.SessionID}}</code> · Revision {{.Revision}} · Approval applies to the stored original.</p>
        <button type="button" class="btn btn-primary" id="approve-plan" data-revision="{{.Revision}}" data-approval="{{.DecisionTag}}">Approve plan</button>
        <span id="approval-message" role="alert"></span>
        <script src="/dashboard/approval.js" defer></script>
      </div>{{end}}
    </div>
  </div>
  {{if .CanAnswer}}<form id="plan-answers" class="card mb-3" data-revision="{{.Revision}}" data-answers="{{.DecisionTag}}">
    <div class="card-body">
      <h1 data-copy="goal">{{.Goal}}</h1>
      <p>Session <code>{{.SessionID}}</code> · Revision {{.Revision}}</p>
      {{with .Context}}<pre data-copy="context">{{.}}</pre>{{end}}
      {{range .Questions}}{{$question := .}}
      <fieldset data-question="{{.ID}}">
        <legend>Question {{.ID}} <span data-copy="prompt-{{.ID}}">{{.Prompt}}</span></legend>
        {{range .Options}}
        <label class="answer-choice">
          <input type="radio" name="question-{{$question.ID}}" value="{{.ID}}"{{if eq .ID $question.Recommended}} data-recommended{{end}} required>
          <span data-copy="option-{{$question.ID}}-{{.ID}}">{{.Label}}</span>
          {{if eq .ID $question.Recommended}}<span class="badge bg-blue-lt">Recommended</span>{{end}}
        </label>
        {{end}}
        <label class="answer-choice"><input type="radio" name="question-{{.ID}}" value="other" required> Other</label>
        <input id="other-{{.ID}}" type="text" class="form-control" aria-label="Other answer for question {{.ID}}" autocomplete="off">
      </fieldset>
      {{end}}
      <div class="d-flex flex-wrap gap-2">
        <button id="select-recommended" class="btn" type="button" disabled>Select recommended</button>
        <button id="submit-answers" class="btn btn-primary" type="submit" disabled>Submit answers</button>
      </div>
      <p id="answers-status" role="status" class="mt-2 mb-0"></p>
    </div>
    <script src="/dashboard/answers.js" defer></script>
  </form>{{end}}
  <script src="/dashboard/duration.js" data-session="{{.SessionID}}" defer></script>
  <script src="/dashboard/translate.js" defer></script>
</nav>{{end}}{{if or (not .Dashboard) (not .CanAnswer)}}<header><h1{{if .Questions}} data-copy="goal"{{end}}>{{.Goal}}</h1><p>Revision {{.Revision}} · Approval {{.Approval}}{{with .ActiveRevision}} · Active revision {{.}}{{end}}</p>{{with .Reason}}<h2>{{if $.Russian}}Запрошенные изменения{{else}}Requested changes{{end}}</h2><pre>{{.}}</pre>{{end}}</header>
{{with .Context}}<pre{{if $.Questions}} data-copy="context"{{end}}>{{.}}</pre>{{end}}{{end}}
{{with .Unmapped}}<h2>Unmapped criteria</h2><p>Ask for explicit task IDs. Run plan-validate for numbered items, then use criterion-map with the reported revision before approval.</p><pre>{{.}}</pre>{{end}}
{{range .Shared}}<h2>{{$.Label .Title}}</h2><pre>{{.Body}}</pre>{{end}}
{{if or (not .Dashboard) (not .CanAnswer)}}{{range .Questions}}{{$question := .}}<section data-question-copy><h2>Question {{.ID}} <span data-copy="prompt-{{.ID}}">{{.Prompt}}</span></h2><ul>{{range .Options}}<li><span data-copy="option-{{$question.ID}}-{{.ID}}">{{.Label}}</span>{{if eq .ID $question.Recommended}} (Recommended){{end}}</li>{{end}}</ul></section>{{end}}{{end}}
{{if .Answers}}<section><h2>Answers submitted</h2>{{range .Answers}}<h3>Question {{.QuestionID}}</h3>{{if .OptionID}}<p>{{.OptionID}}. {{.Label}}</p>{{else}}<pre>{{.Text}}</pre>{{end}}{{end}}</section>{{end}}
{{range .Tasks}}<section>
<h2>{{if $.Russian}}Задача{{else}}Task{{end}} {{.ID}} {{.Summary}}</h2>{{if or $.Dashboard $.Russian}}{{$taskID := .ID}}{{with index $.Progress .ID}}<span data-progress="{{$taskID}}"{{with .Since}} data-since="{{.}}"{{end}}>{{.Text}}</span>{{else}}<span data-progress="{{$taskID}}" hidden></span>{{end}}{{end}}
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
	markdown := def.Markdown(revision)
	view := View{Definition: def, PlanRevision: revision, Reason: reason}
	// An ampersand takes ten bytes after HTML and JSON escaping. Reserve
	// the largest Other answer for every group, including later decisions.
	if len(def.Questions) > 0 {
		worst := strings.Repeat("&", rpc.MaxAnswerBytes)
		for _, q := range def.Questions {
			view.Answers = append(view.Answers, rpc.Answer{QuestionID: q.ID, Text: worst})
		}
	}
	html, err := view.HTML(false)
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
