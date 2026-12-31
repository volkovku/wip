# wip — Work in progress

`wip` keeps a local record of a project’s sessions, plans, progress and agent reports. A new agent can find the next action without reading the full history. A person can follow the same work in a [local dashboard](#follow-work-in-the-browser).

Start with the [installation and recovery guide](docs/INSTALL.md) for a complete session from an empty database. See the [command reference](docs/WORKFLOW.md#session-commands) for flags and the [resume benchmark](docs/RESUME.md) for measured examples.

## How it works

The Linux executable starts one local server. Only the server accesses SQLite. The CLI uses authenticated HTTP JSON-RPC. An agent supplies the project ID, issue, branch and working tree. URLs, commands and paths stay inert. The application never inspects the working tree, contacts an issue tracker or runs a reported check.

Use `project-list` and `session-list` to recover an ID. Within a session, import a Markdown plan or add individual tasks. Changes to order, dependencies, requirements, criteria or required checks create a revision for approval. Hand off a claim, pause work or record a decision without losing that revision. After task completion, `session-next` points to outstanding verification, review or closure.

For open decisions, [ask questions on Full plan](docs/WORKFLOW.md#ask-questions-before-approval). Use `plan-wait --answers` to collect the choices and publish a new proposal for explicit approval.

Start a handoff with `plan-show` to read the active goal, description, shared requirements and session checks. If another agent is editing a draft, the default view keeps the approved scope. Save a portable record of the plan, progress, checkpoint and review evidence with `session-export`.

Use `session-context` for a compact handoff with the current claim, version, source and outstanding checks. See [session context](docs/WORKFLOW.md#session-context) for field limits and task selection.

Use `checkpoint-set` to record where work stopped. A new worker can use `checkpoint-show` to distinguish the last verified snapshot from unfinished changes. Match required task reports to that snapshot before closing each task. A [checkpoint blocker](docs/WORKFLOW.md#session-checkpoints) holds the entire session until a worker replaces the report. For [a complete example](docs/INSTALL.md#hand-off-work-and-report-results), follow one task from handoff through verification and review of the same source.

An agent can [reopen a task](docs/WORKFLOW.md#task-progress) or request an early review with `task-review`. Use `correction-add` and `correction-check` to track fixes to review findings within the agreed scope. Changes to the requirements still need the owner's approval.

The [invocation log](docs/WORKFLOW.md#retrospective-analysis) separates command attempts from workflow events. Use the dashboard or `wip session-history --session-id "$session_id" --commands` to inspect calls and totals.

## Linux build and smoke test

With Go 1.27 or later, build from the repository root and check local help.

```sh
bash scripts/prepare-libretranslate.sh
CGO_ENABLED=0 go build ./cmd/wip
./wip --help
./wip session-start --help
./wip session-stats --help
./wip plan-show --help
./wip plan-validate --help
./wip criterion-map --help
./wip task-add --help
./wip task-check --help
./wip task-done --help
./wip session-verify --help
./wip session-export --help
./wip password-set --help
./wip password-status --help
./wip password-clear --help
```

All fourteen help commands exit with code 0 and print usage to stdout. Root help lists all available commands. Help and argument validation work offline without a server or a database.

```sh
./wip session-status
./wip project-list --json
```

The first command exits with code 2 because it needs `--session-id`. With the server stopped, the second exits with code 1 and suggests `wip server-start`. Both write diagnostics to stderr and leave stdout empty.

Run this check on a machine with no running wip server.

```sh
./wip server-state
./wip server-start
./wip server-start
./wip server-state --json
./wip server-stop
./wip server-state
```

Expect `stopped`, the same loopback RPC URL on both starts, a JSON report with `state` set to `running` and that endpoint, then `stopped` twice. Both starts wait for authenticated readiness. See [local operation](docs/WORKFLOW.md#local-operation) for discovery and failures.

## Follow work in the browser

Run `wip server-state` and replace `/rpc` in the reported URL with `/dashboard/`. For example, open `http://127.0.0.1:41873/dashboard/` when the endpoint is `http://127.0.0.1:41873/rpc`. The root path redirects there. Use the current port after a restart.

Open a session by its UUID to see progress and tasks. Choose **Statistics** for [time and attempts](docs/WORKFLOW.md#session-statistics). Choose **Activity** for **Timeline**, **Commands** and **Steps**. Select **Session** to return to the overview.

**Projects** and the overview show the session stage and actual work time. Select session checkboxes across visible groups to approve pending revisions or review a group for deletion. The row icons offer the same actions for a single session. See the [browser workflow](docs/WORKFLOW.md#human-workflow).

Open **Full plan** to read the original. Choose **Русский** to translate the displayed revision with [embedded LibreTranslate](docs/TRANSLATION.md) by default. The server owner can [opt in to Google Translate](docs/TRANSLATION.md#choose-a-translation-provider) for all sessions. **Original** restores the source immediately. The server saves successful translations in its [private database](docs/INSTALL.md#files-and-offline-backup) for reuse after reloads and restarts. Approval always applies to the stored revision. Use `wip plan-preview` for a standalone offline copy. See the [browser workflow](docs/WORKFLOW.md#human-workflow) for the transfer and retry behavior.

Use **Approve plan** on the current numbered **Full plan** page to approve its stored original. The agent can [wait for that revision](docs/WORKFLOW.md#plan-revisions) with `wip plan-wait --session-id "$session_id" --revision "$revision" --json`. A successful wait leads to `session-next` without submitting a second approval.

Choose the trash icon on **Projects** or **Delete session** in **Session details** to review the project, issue, UUID and state. **Delete permanently** removes the reviewed sessions and their stored records. Worktrees, snapshots and exported files stay on disk.

**Anyone who can reach the loopback port can view sessions, approve plans and delete sessions when the password file is absent.** Run `wip password-set` as the server user and enter the new password twice with echo off. For automation, redirect a single line from a private source into `wip password-set --stdin`. Sign in as `wip`.

Use `wip password-status` to check the saved setting. For a legacy plaintext file or invalid verifier, startup and status fail until you replace it with `wip password-set` or remove protection with `wip password-clear`. To apply a change to a running instance, run `wip server-stop` then `wip server-start`. See the [password commands](docs/WORKFLOW.md#dashboard-password) and [browser workflow](docs/WORKFLOW.md#human-workflow).

## Start and inspect a session

Commands follow the [`wip <resource>-<action>` convention](docs/WORKFLOW.md#command-names). Start the server once per machine. Pass the same `--project-id` for all sessions of a project, even across branches and worktrees. The worktree directory can be absent.

```sh
wip server-start
wip server-state

session_id=$(wip session-start \
  --project-id ader \
  --issue "Preserve link selection across resize" \
  --branch issue/link-navigation \
  --working-tree /src/ader-links)

wip plan-validate --session-id "$session_id" plan.md
wip plan-import --session-id "$session_id" plan.md
wip plan-validate --session-id "$session_id" --json
wip plan-export --session-id "$session_id" > saved.md
wip plan-preview --session-id "$session_id" --revision 1 > review.html

wip plan-approve --session-id "$session_id" --revision 1
wip plan-show --session-id "$session_id"
wip session-next --session-id "$session_id"
wip task-list --session-id "$session_id"
wip task-show 3 --session-id "$session_id"
step_id=$(wip task-start 3 --session-id "$session_id" --actor Ada)
wip task-block 3 --session-id "$session_id" --reason "Waiting for a resize example"
wip task-unblock 3 --session-id "$session_id"
wip task-handoff 3 --session-id "$session_id" \
  '{"reporter":"Ada","done":["Recorded the selection"],"remaining":["Check resize"],"decisions":[],"uncertainties":[]}'
wip step-finish "$step_id" --outcome succeeded --session-id "$session_id"
wip task-show 3 --session-id "$session_id"
wip task-start 3 --session-id "$session_id" --actor Ben
wip task-check 3 --session-id "$session_id" \
  '{"reporter":"Ben","revision":1,"criterion_id":1,"name":"The second link stays highlighted while visible.","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z"}'
wip task-check 3 --session-id "$session_id" \
  '{"reporter":"Ben","revision":1,"name":"Check the highlight and counter through the reader UI.","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z"}'
wip task-done 3 --session-id "$session_id" --actor Ben
wip session-verify --session-id "$session_id" \
  '{"reporter":"Ada","revision":1,"name":"go test ./...","outcome":"failed","started_at":"2026-12-27T09:01:00Z","finished_at":"2026-12-27T09:01:08Z","evidence":["/missing/test.log"]}'
wip session-next --session-id "$session_id"
wip session-history 3 --session-id "$session_id"
wip session-history 3 --session-id "$session_id" --commands --json

wip session-status --session-id "$session_id"
wip session-status --session-id "$session_id" --json
wip session-stats --session-id "$session_id"
wip session-stats --session-id "$session_id" --stage focused_checks --page 2 --json
```

Save the [five-task example](docs/WORKFLOW.md#plan-revisions) as `plan.md`. The CLI reads one regular UTF-8 file of up to 1 MiB, including a bare filename. Import prints the new revision number. Open `review.html` offline. Approve the revision shown there or request changes with `wip plan-reject --session-id "$session_id" --revision 1 --reason "Specify which occurrence stays selected."`. Each import needs a new approval. To revise the plan, edit `saved.md` and import it again with the same session ID.

To [build a plan without a file](docs/WORKFLOW.md#build-and-validate-a-plan-without-a-file), start with `plan-edit` in a new session. Use the ID returned by `task-add` to make the second task wait for the first.

```sh
wip plan-edit --session-id "$session_id" --goal "Preserve link selection on resize"
first=$(wip task-add --session-id "$session_id" --summary "Prepare two links")
wip task-add --session-id "$session_id" --summary "Resize the reader" --requires "$first"
wip plan-validate --session-id "$session_id"
```

When [importing a checklist](docs/WORKFLOW.md#migrating-a-checklist), inspect the stored plan with `plan-validate`. If its status is `unresolved`, use `criterion-map` with the reported revision and the intended task ID. Validate again after each assignment, then preview the final revision for approval.

After approval, edits and imports create drafts. Use `wip plan-draft --session-id "$session_id"` to copy the approved plan explicitly. The active plan keeps its progress until you approve the proposed revision. Use `wip plan-discard --session-id "$session_id" --revision 2` to discard draft 2 and return to the approved plan.

The status report shows the issue goal, state, workflow stage, progress, blocked count, reason, project, branch, worktree and UTC timestamps. The Activity line shows the latest recorded workflow time. JSON also includes the full issue and both identifiers. Use `wip server-stop` to shut down the server for all sessions. Start it again and repeat the status command with the same UUID.

The five-task example starts at 0/5. After approval, `session-next` recommends task 1 and prints the command for its details. `task-list` shows tasks in saved order. Use `task-show 3` to inspect the third task, its applicable requirements, criteria and checks. Add `--json` to any query for the structured result. The [agent workflow](docs/WORKFLOW.md#agent-workflow) explains how claims and blockers affect selection.

The next worker can read the latest handoff with `task-show 3` and claim the task with `task-start 3`. After reporting each criterion and local check separately, the worker can complete the task with `task-done 3`. Use the version from the details in `--if-version` to reject a write based on an older view. See [task progress](docs/WORKFLOW.md#task-progress).

Run checks outside `wip`. Save one [agent report](docs/WORKFLOW.md#report-input) per attempt. A recorded failure is a successful command. Inspect the latest task reports with `task-show` and session reports with `session-status`. Use `session-history` or **Activity** → **Timeline** for every attempt and its evidence. An approved revision starts with an empty set of applicable results.

A claim opens one implementation step. Finishing that step releases the claim and leaves the task open. Use `wip step-start "Inspect links" --session-id "$session_id" --task-id 3` to time a separate activity. A session can have several open steps. Each start prints a new step ID. Finish it once with `succeeded`, `failed`, `cancelled` or `interrupted`. An open step survives a restart. To retry, start a new step with the same name. The optional `--task-id 3` requires an existing open task 3 in that session. Import a plan to create tasks. See [steps and notes](docs/WORKFLOW.md#steps-and-notes).

Use `--issue ./issue.md` to import a regular UTF-8 file of up to 1 MiB. The CLI reads explicit paths starting with `./`, `../` or `/`. A bare filename is a prompt. HTTP(S) URLs stay references. See [session identity](docs/ARCHITECTURE.md#session-identity) for details.

See the [glossary](GLOSSARY.md), [architecture](docs/ARCHITECTURE.md), [technology stack](docs/STACK.md), [workflow](docs/WORKFLOW.md) and [implementation plan](docs/TASKS.md) for the first release.

## Original proposal

The historical examples below use the provisional command name `work`. See the [current command reference](docs/WORKFLOW.md#command-names) for the supported interface.

### Why this might help

In Ader's link navigation feature, verification history accounted for 18,076 of the 31,400 bytes in `currentwork.md`. A worker picking up one task needed the goal, the applicable constraints, the task itself and the last verified state. Most of the history mattered only when investigating a failure.

Keep the full plan easy for a person to read and approve. Let a worker ask for progressively more detail.

### Proposed interaction

```text
$ work next
Link navigation · 2/5 tasks complete
#3 Preserve link selection across resize
Details available via work show 3

$ work show 3
#3 Preserve link selection across resize

Select the second of two links with the same target. Resize the terminal.
- If the selected occurrence stays visible, keep it selected and
  recompute its position among the visible links.
- If it leaves the spread, close the preview and clear the selection.
- Check the highlight and counter through the reader UI.
```

| Command | Result |
| --- | --- |
| `work status` | Goal, stage, progress, last verified state and blockers |
| `work list` | One line per task with its stable ID, status and summary |
| `work next` | Next action, including a pending approval, check or review |
| `work show 3` | Task details, relevant shared requirements, examples and acceptance criteria |
| `work done 3` | Record completion and the checks that passed on the tested source |
| `work history 3` | Changes, checks and review findings for task 3 |
| `work history` | Chronological history for the whole feature |
| `work preview` | Render the full current plan as local HTML for approval |

### Behavior worth preserving

- Keep task IDs stable when inserting corrections or reordering work.
- Make `next` read-only. Repeating it should give the same answer until the state changes. After the last task, surface outstanding verification or review before declaring the feature complete.
- Keep each check result with the source information reported by the agent. Preserve superseded results in history.
- Record transitions automatically. Keep routine output short and show history only on request. Link to detailed evidence when a failure or replay warrants it.
- Keep one authoritative representation of the current plan. A preview should show the exact requirements awaiting approval.

### A small first experiment

Start with a local Go CLI over the existing Markdown plan. Try `status`, `list`, `next` and `show` first. Reuse the existing HTML preview. Compare this with the [current shell queries](docs/RESUME.md) on a few real features.

Give a fresh worker just the checkout and plan location. Check whether it can identify the next action, recover the right acceptance criteria and recognize a pending review. Measure how much text it reads and how often it needs the full plan.

If the experiment helps, add completion and automatic history. Consider SQLite if concurrent writers, dependencies or history queries justify it. In that design, generate Markdown and HTML from the database. A web interface could later support human review, comments and approval.

### Open questions

- How should a feature be identified across repositories, branches and temporary worktrees?
- How should manual Markdown edits affect task IDs, history and prior approval?
- Where should local history live, and what should survive cleanup of a worktree?
- What should happen if two workers try to complete the same task?
