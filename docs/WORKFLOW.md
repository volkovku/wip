# wip — Work in progress

`wip` helps a coding agent resume a feature from a short, reliable description of what to do next. A person can follow the same work in a browser, inspect the full plan and see which checks support a completion claim.

This document defines the first release behavior for the [implementation tasks](TASKS.md). See the [architecture](ARCHITECTURE.md) for the JSON-RPC contract, the [technology stack](STACK.md) for implementation choices and the [original proposal](../README.md#original-proposal) for background.

## Current CLI

The [Linux build](../README.md#linux-build-and-smoke-test) supports local help and validation for `server-start`, `server-state`, `server-stop`, `project-list`, `session-list`, `session-start`, `session-status`, `session-next`, `task-list`, `task-show`, `step-start`, `step-finish`, `plan-import`, `plan-export`, `plan-preview`, `plan-approve`, `plan-reject`, `task-start`, `task-block`, `task-unblock`, `task-handoff`, `task-check`, `task-done`, `session-verify`, `session-history`, `password-set`, `password-status` and `password-clear`. Use `wip --help` or add `--help` to a command for its flags. Help exits with code 0.

- `session-list` accepts an optional `--project-id` filter. Omit it for all projects.
- `session-start` requires `--project-id`, `--issue`, `--branch` and `--working-tree`. The CLI preserves the supplied text and labels.
- `session-status`, `session-next`, `task-list` and `task-show` require a UUID in `--session-id`. `task-show` and all six task writes take a positive decimal task ID through 9223372036854775807. `session-history` accepts an optional task ID and requires `--session-id`. The CLI checks syntax and rejects repeated flags locally.
- `step-start` requires a name and `--session-id`. Use `--task-id` for an existing open task.
- `step-finish` requires a step ID, `--session-id` and `--outcome`.

Blank required values and explicitly blank filters are usage errors. Invalid arguments exit with code 2. All 28 commands accept `--json`. Errors go to stderr with empty stdout in either output mode.

The three server commands, the three password commands, session creation, all four agent queries, all five plan commands, all six task writes, session verification, history and both step commands work now. Discovery commands `project-list` and `session-list` are pending. When a command needs an absent server, the CLI suggests `wip server-start`. Runtime failures, including an unknown session or an unreadable issue file, exit with code 1. The remaining sections also describe commands planned for the first release.

## Command names

Use `wip <resource>-<action>` with a singular resource name. For example, `session-start` creates a session, `task-start` claims a task and `step-start` opens a named step. Use `session-next` to ask what to do next, since the answer can be a plan decision, a task or a final review.

The CLI starts the server locally with `server-start` and checks readiness with `server.state`. Except for the local password commands, every other command maps to a `<resource>.<action>` JSON-RPC method. For example, `task-show` calls `task.show`.

See the [server lifecycle](ARCHITECTURE.md#server-lifecycle), [discovery commands](#finding-a-session), [session creation example](#agent-workflow) and [commands for an existing session](#session-commands).

## Local operation

Start the local server with `wip server-start`. Both the first start and a repeat print the same live RPC URL after authenticated readiness. The server runs in the background. Use `wip server-stop` to wait for shutdown and print `stopped`. Stopping an absent server exits with code 1.

Run `wip server-state` to see `running` and the RPC URL, `stopped` when no process owns the service, or `unavailable` when the owner cannot be verified. All three reports exit with code 0. With `--json`, each lifecycle command returns `state` and `endpoint`. Only a running server supplies an endpoint. The [server lifecycle](ARCHITECTURE.md#server-lifecycle) describes startup, shutdown and discovery.

The server stores `wip.db` in its owner's private application data directory. It applies pending migrations before reporting readiness. If an upgrade fails, the server rolls back the entire batch and reports the error. A later startup can retry the upgrade.

| Platform | Data directory |
| --- | --- |
| Linux | `$XDG_DATA_HOME/wip` or `~/.local/share/wip` |
| macOS | `~/Library/Application Support/wip` |
| Windows | `%LOCALAPPDATA%\wip` |

SQLite is authoritative for plans, progress, decisions, checks and history. Markdown imports create explicit revisions. Markdown exports and HTML previews render a selected revision. Editing an export has no effect until someone imports it. Removing a worktree leaves the session and its history intact.

## Dashboard password

Run these commands offline as the server user with the same absolute `XDG_CONFIG_HOME`. They access only `$XDG_CONFIG_HOME/wip/dashboard-password`, which defaults to `~/.config/wip/dashboard-password`.

- `wip password-set` prompts twice on stderr with echo off. Press Enter to submit each line or Ctrl+C to cancel. For automation, redirect one line into `wip password-set --stdin` and close the input. Supply 1–4096 bytes of nonblank UTF-8 without control characters. Spaces count. One optional LF or CRLF terminator on redirected input does not count.
- `wip password-status` reports the saved configuration for the next start. A legacy plaintext file or malformed verifier prevents startup and status. Run `wip password-set` to replace it explicitly.
- `wip password-clear` removes the private file immediately, even if its contents are invalid. It succeeds when the file is absent. Anyone who can reach the loopback port can read the dashboard after an unprotected start.

With `--json`, each command reports the resulting setting as `{"enabled":true}` or `{"enabled":false}`. A running server retains its original setting even on a repeated start. Run `wip server-stop` then `wip server-start` to apply changes. Sign in as `wip` when protection is enabled.

## Identity and time

| Record | Meaning |
| --- | --- |
| Project | The agent supplies a stable `project_id` to group sessions across branches and worktrees. |
| Session | One work effort that may span several agent conversations. It has a globally unique `session_id`, a required `project_id`, an issue and the supplied branch and worktree labels. |
| Task | A unit of planned work. Its stable ID is unique within the session. Display order is independent of identity. |
| Step | One attempt at an activity such as planning, approval, implementation, verification, review or handoff. It belongs to a session and optionally to a task. |
| Event | A timestamped record of a transition, with its actor and affected IDs. Append it in the same transaction as the change. |
| Invocation | One attempt to run a session command. Repeated reads and retries each have their own invocation ID, even when no workflow event occurs. |

Record `started_at` and `finished_at` for sessions and every step. Store UTC instants as integer microseconds since the Unix epoch and expose RFC 3339 timestamps in the CLI and API. Display dates and times with a time zone in the browser. Only open records can have a null finish time. An instantaneous action can start and finish at the same instant.

Failed, cancelled and interrupted attempts retain both timestamps. If the end of an interrupted attempt is unknown, record when the interruption was detected and label that time as observed. A retry gets a new step ID. Order events by a persistent sequence when timestamps tie.

## Finding a session

[WIP-16](tasks/WIP-16-session-discovery.md) will add these discovery commands.

These read-only queries run against the local server before the agent selects a session. Neither takes `--session-id`. Use the returned UUID explicitly on subsequent session commands.

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `project-list` | `project.list` | Stored project IDs and session counts |
| `session-list [--project-id <id>]` | `session.list` | Session IDs, project IDs, states and short issue summaries, optionally filtered by exact project ID |

```sh
wip project-list
wip session-list --project-id ader --json
```

## Agent workflow

Use the distinction in [Taskledger](https://pypi.org/project/taskledger/) between a workflow decision and the next implementation task. A pending review can be the next action even when every task is complete.

Start a session with the required `--project-id`, issue, branch name and worktree label. The server stores the supplied project ID and returns a fresh session UUID. Subsequent commands use `--session-id` alone to select the session and its project.

```sh
session_id=$(wip session-start \
  --project-id ader \
  --issue "Preserve link selection across resize" \
  --branch issue/link-navigation \
  --working-tree /src/ader-links)

wip session-status --session-id "$session_id"
wip session-status --session-id "$session_id" --json
```

The `--issue` flag also accepts a URL such as `https://example.org/issues/42` or an explicit file such as `./issue.md`. A URL stays a reference. A file path starts with `./`, `../` or `/`. The CLI sends the file contents to the server. Each issue must contain nonblank UTF-8 text of at most 1 MiB. See [session identity](ARCHITECTURE.md#session-identity) for details.

The text report shows the first nonblank line of the issue, trimmed and abbreviated after 120 Unicode characters, followed by the state, workflow stage, progress, blocked count, reason, project, branch, worktree and UTC timestamps. Activity starts at session creation and advances on successful plan imports, decisions, task writes, session check reports and step transitions. Reads, rejected commands and restarts leave it unchanged. The JSON result includes the full original issue and both identifiers. Keep the UUID to retrieve the same data after a restart.

Import a plan and save a standalone preview for review.

```sh
wip plan-import --session-id "$session_id" currentwork.md
wip plan-preview --session-id "$session_id" > review.html
```

The owner approves the exact revision with `wip plan-approve --session-id "$session_id" --revision 1` for a first import. The five explicit tasks below start at 0/5. For the 2/5 example, import a checklist with the first two items checked, then import the explicit plan with the same IDs and the title Link navigation. Approve revision 2. On a fresh database these four events give task 3 version 4. Event IDs depend on earlier activity across sessions.

```text
$ wip session-next --session-id "$session_id"
Link navigation · 2/5 tasks complete
Agent · Start #3 Preserve link selection across resize
Details available via wip task-show 3 --session-id 51a935b3-1f24-4832-92e4-712ce2504917

$ wip task-show 3 --session-id "$session_id"
#3 Preserve link selection across resize
Status open
Version 4
Select the second of two links with the same target.
Resize the terminal. If the occurrence stays visible, recompute its position.
Otherwise close the preview and clear the selection.
Shared requirement 1
Keep navigation local.
Requirement 2
Distinguish links with the same target.
Examples
Select the second link, then resize the terminal.
Criterion 1
The second link stays highlighted while visible.
Session checks
- go test ./...
Task checks
- Check the highlight and counter through the reader UI.
```

All four queries return the canonical `session_id` and unchanged `project_id`. With no plan, status and next report 0/0 with null revision and approval. List and show require a plan. The task ID must belong to the current revision.

- `session-status` includes the full issue and a `workflow` object with `revision`, `approval`, `stage`, `completed`, `total`, `blocked`, `reason` and `latest_reports`. The array lists the latest session reports for the current revision, newest first. Each summary contains `name`, `outcome`, `reporter` and `finished_at`. If the encoded workflow exceeds its 8192-byte allowance, the server keeps whole summaries from the start of the list and returns `omitted_reports` and `reports_hint` with `session-history`.
- `session-next` uses the plan title or the issue goal, gives the revision, approval and progress, and returns `action`, `actor`, `reason`, `task_id` and `summary`. The last two fields are null for actions without a task.
- `task-list` returns the revision, approval and ordered `tasks` with `task_id`, `status` and `summary`. Closed tasks take precedence over blocks, then active claims and open work.
- `task-show` includes the selected task, `version`, `details`, `shared_requirements`, `requirements`, `examples`, `criteria`, `session_checks`, `checks`, `claim`, `block_reason`, `unmet_prerequisites` and the latest `handoff`. When task reports exist for this revision, `latest_reports` includes their summaries in descending event order. Requirements and criteria carry `id` and `text`. A claim includes `actor` and `step_id`, even under a block. Missing optional values are null and empty collections are arrays.

Pause, block, dependency and handoff records influence these reads. Pause and dependency editing are planned.

## Session commands

The current build supports the four agent queries, plan revisions and decisions, task claims, completions, blocks, unblocks, handoffs, task and session check reports, both step commands and both history views. The tables also describe commands planned for the first release.

Every command below requires `--session-id <session_id>`. The CLI passes this value as `params.session_id` on every call. Task numbers are local to that session. Examples use task 3. Use `--json` for machine-readable output with both `project_id` and `session_id`. Reject missing or unknown session IDs even if only one session is open.

### Session state

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `session-status` | `session.status` | Goal, stage, progress, blockers and latest reported results |
| `session-pause [--reason <text>]` | `session.pause` | Pause work and retain the current task, claims and open steps |
| `session-resume` | `session.resume` | Continue the same session and preserve existing blockers |
| `session-next` | `session.next` | One action, who can take it and why, or an explicit blocked or complete result |
| `session-history [<task_id>] [--commands]` | `session.history` | Workflow events by default. Use `--commands` for the [invocation log and summary](#retrospective-analysis) |
| `session-verify <report>` | `session.verify` | Store one agent check result for the session |
| `session-review <report>` | `session.review` | Record a review decision and associated findings |
| `session-finish` | `session.finish` | Recheck completion conditions and close the session |

While paused, allow reads and reports about ongoing work. Reject starting tasks or steps and completing tasks or the session. A finished session cannot be resumed.

### Plan revisions

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `plan-import <file>` | `plan.import` | Import a new plan revision |
| `plan-export [--revision <n>]` | `plan.export` | Render the stored revision as Markdown |
| `plan-preview [--revision <n>]` | `plan.preview` | Full plan with its revision and approval state |
| `plan-approve --revision <n> [--actor <name>]` | `plan.approve` | Record approval of the previewed revision |
| `plan-reject --revision <n> --reason <text> [--actor <name>]` | `plan.reject` | Record the rejection and requested changes against that revision |

Import reads a regular file, including a bare filename, and prints its new revision number. Use UTF-8 text up to 1 MiB with LF or CRLF line endings and optional tabs. The CLI and server reject blank text, malformed UTF-8 and unsafe control characters. Both views write to stdout and default to the latest revision. Export produces Markdown. Preview produces standalone HTML with links and images shown as inert text. Use `--json` for the identifiers, revision, approval state and selected document.

Save this example as `plan.md`.

```markdown
# Preserve link selection across resize

## Requirement 1
Keep navigation local.

## Checks
- go test ./...

## Task 1 Find the selected link
Record its position in the spread.

## Task 2 Resize the terminal

## Task 3 Preserve link selection across resize
Select the second of two links with the same target.
Resize the terminal. If the occurrence stays visible, recompute its position.
Otherwise close the preview and clear the selection.

### Requirement 2
Distinguish links with the same target.

### Examples
Select the second link, then resize the terminal.

### Criterion 1
The second link stays highlighted while visible.

### Checks
- Check the highlight and counter through the reader UI.

## Task 4 Clear hidden selections

## Task 5 Review the result
```

Use one `#` goal and at least one `## Task <id> <summary>`. A goal or task can have a body. Before the tasks, use `## Requirement <id>` and at most one `## Checks` list. Within a task, use `### Requirement <id>`, `### Criterion <id>`, at most one `### Examples` section and one `### Checks` list. Named sections need content. Fenced examples preserve headings and checkboxes as text. IDs are positive decimal integers through 9223372036854775807. Task, requirement and criterion IDs are separate. Shared and local requirements share one ID space.

Each import creates a revision starting at 1, even when the file is unchanged. Edit an export and import it to reorder tasks or change their definitions. Keep IDs to preserve state and step references. New tasks start open. Omitting a task reserves its ID and removes it from the current plan. Finish its open steps first. Earlier revisions remain readable after restart and session completion. Imports require an open session. Metadata in the file cannot choose a revision, grant approval or change a task's state.

For a first import, a titled legacy plan can use `## Implementation` or `## Ordered implementation` with top-level `- [ ]` and `- [x]` items. IDs start at 1 in file order. Nested instructions become task details in fenced text blocks. Shared sections become fenced plan context. The `## Checkpoint` section is excluded. Checked tasks start closed with an imported closure note and no check reports. If a generated ID already belongs to a task, import a plan with explicit IDs instead. Use the explicit IDs in an export for later edits.

Every revision starts pending. The owner can record a decision against the latest revision of an open session. Use the revision shown in the preview. If a newer import supersedes it, preview the latest revision before deciding again.

```sh
wip plan-reject --session-id "$session_id" --revision 1 \
  --reason "Specify which occurrence stays selected." --actor reviewer
wip plan-preview --session-id "$session_id" --revision 1 > feedback.html
wip plan-approve --session-id "$session_id" --revision 1
```

Each decision prints the revision and state, such as `1 rejected` or `1 approved`. With `--json`, both commands return `session_id`, `project_id`, `revision` and `approval`. The last decision wins, including repeated decisions on one revision. Preview shows the current rejection reason as escaped text. Export includes the state in its status comment. Approval clears feedback from the preview and preserves the rejection in history.

The actor defaults to `owner`. Actor names identify the caller's reported attribution. Use nonblank UTF-8 without unsafe controls. Rejection requires a reason and allows tabs and LF or CRLF line breaks. Both fields preserve surrounding spaces. Use `--reason=<text>` or `--actor=<name>` for values starting with two dashes.

### Task editing and dependencies

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `task-add --summary <text> [--details <text>]` | `task.add` | Append a task and return its stable ID |
| `task-edit 3 [--summary <text>] [--details <text>]` | `task.edit` | Update the supplied fields, requiring at least one |
| `task-delete 3` | `task.delete` | Remove an inactive task from the plan while retaining its ID and history |
| `task-move 3 --position <n>` | `task.move` | Move task 3 to a one-based position without renumbering tasks |
| `dependency-add 3 --requires 2` | `dependency.add` | Make task 2 a prerequisite for task 3 |
| `dependency-remove 3 --requires 2` | `dependency.remove` | Remove that prerequisite |
| `dependency-list 3` | `dependency.list` | List direct prerequisites and their current states |

Use `--session-id` on every command. With no existing plan, `task-add` takes the goal from the issue and creates revision 1. Later tasks append to the current plan. A summary is one nonblank line. Omit a field to preserve it or use `--details=` to clear details. Task positions start at 1. Removing the last task leaves an empty pending revision. Its export has a `<!-- wip: no tasks -->` marker for re-import into an existing plan. The next task gets a new ID above every previous task ID.

Remove dependencies involving a task before deleting it. Reject cycles, self-dependencies, duplicates and references to missing tasks. A task becomes eligible only when all prerequisites are complete and any manual block has been cleared. Individual edits carry dependencies forward. Markdown imports replace the plan and start with no dependency edges. `dependency-list` shows direct prerequisites by ascending task ID and includes their current status. Its JSON result contains `prerequisites` with `task_id` and `status` for each entry.

### Requirements and criteria

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `requirement-add <text> [--task-id 3]` | `requirement.add` | Add a shared or task-specific requirement and return its ID |
| `requirement-edit <id> <text>` | `requirement.edit` | Replace the requirement text |
| `requirement-delete <id>` | `requirement.delete` | Remove a requirement from the current plan |
| `requirement-list [--task-id 3]` | `requirement.list` | List all requirements or those applicable to task 3, including shared ones |
| `criterion-add 3 <text>` | `criterion.add` | Add an acceptance criterion to task 3 and return its ID |
| `criterion-edit <id> <text>` | `criterion.edit` | Replace the criterion text |
| `criterion-delete <id>` | `criterion.delete` | Remove a criterion from the current plan |
| `criterion-list 3` | `criterion.list` | List task 3's acceptance criteria |

Requirement and criterion IDs are stable within the session. New IDs exceed previous IDs of the same kind, including deleted entries. With no task filter, `requirement-list` returns the shared requirements followed by local requirements in plan order. A task filter keeps shared and matching local requirements. The `requirements` and `criteria` arrays contain `id`, `text` and `task_id` for local entries. Shared entries omit `task_id`. Lists preserve approval and create no workflow events.

Each successful edit creates one pending revision and one history event. The previous revision and its reports remain available. Review the new plan with `plan-preview` or `plan-export` and approve it before continuing implementation. The editor accepts up to 1 MiB per text field and rejects changes that would alter the structure of the exported Markdown or exceed the view size limit.

Creation prints the new ID. Other edits print the revision and `pending`. With `--json`, edits and lists return `session_id`, `project_id`, `revision` and `approval`. Edits include the affected `task_id`, `requirement_id` or `criterion_id` and the prerequisite ID as `requires` for dependency changes. RPC parameters use the same names as the CLI flags with underscores in place of hyphens. Positional IDs use the corresponding ID field and positional text uses `text`.

### Task progress

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `task-list` | `task.list` | One line per task with its stable ID, status and summary |
| `task-show 3` | `task.show` | Task, relevant shared requirements, examples, acceptance criteria, required checks, latest reports and handoff |
| `task-start 3 [--actor <name>]` | `task.start` | Claim the task and open an implementation step |
| `task-block 3 --reason <text>` | `task.block` | Record a manual blocker and its reason |
| `task-unblock 3` | `task.unblock` | Clear the manual block while preserving dependencies and the previous task state |
| `task-check 3 <report>` | `task.check` | Store an agent's check result for task 3 |
| `task-done 3 [--actor <name>]` | `task.done` | Check required reports in storage and close the task atomically |
| `task-handoff 3 <report>` | `task.handoff` | Record progress, decisions, remaining work and uncertainties for the next worker |

Use `wip task-start 3 --session-id "$session_id" --actor worker` to claim an open task in the approved current revision. The actor defaults to `agent`. Only one worker can hold the claim at a time. The command prints the new implementation step ID and supports the same JSON fields as `step-start`.

Use `--if-version N` with `task-start`, `task-block`, `task-unblock`, `task-handoff`, `task-check` or `task-done` to require the version displayed by `task-show`. The server compares the latest event ID for this task or a plan import, edit or decision in this session. A change to another task or a read leaves the version stable. On conflict, reload the task with the suggested command before deciding whether to retry.

A manual block holds open or active work. A block or an unmet prerequisite prevents starting or completing the task. Unblocking clears the manual reason and preserves any prerequisites and live claim. Use `--actor` to attribute either operation, defaulting to `agent`. The reason follows the same text rules as plan rejection. A pause prevents claims and completion. During a pause or pending approval, workers can still block, unblock and hand off current open tasks.

A handoff preserves approval, claims, steps and blocks. The reporter identifies themselves in the report. The holder finishes the step explicitly. The next worker reads the latest report with `task-show` and claims the task with `task-start`. Block, unblock, handoff and completion return `project_id`, `session_id`, `task_id`, `revision` and the resulting `version` with `--json`.

Use `step-finish` with any valid outcome to release the claim. The task stays open. A retry creates a new step and checks approval again. A new decision, a restart or an import retaining the task preserves the claim. An ordinary named step can start without approval and has its own lifetime, even if named `implementation`.

Use `wip task-done 3 --session-id "$session_id" --actor Ben` to complete an eligible task in the approved current revision. The session must be open and unpaused. Ben can close an unclaimed task or finish Ada's claim. In the latter case the server finishes her implementation step as `succeeded` and records both events under Ben's name. Other steps remain open. The actor defaults to `agent`.

Each criterion and each distinct local check needs its own latest passing report. The first pending item in plan order appears in the error with its state and a command to reload the task. After supplying the missing report, refresh the version before using `--if-version`. A successful command prints `Task #3 completed · version N`, where N is the completion event ID.

### Steps and notes

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `step-start <name> [--task-id 3]` | `step.start` | Open a named step at session or task scope and return its `step_id` |
| `step-finish <step_id> --outcome <value>` | `step.finish` | Record the finish time and outcome of that open step |
| `comment-add <text> [--task-id 3]` | `comment.add` | Append a comment to the session or task timeline |
| `decision-add <text> [--task-id 3] [--reason <text>]` | `decision.add` | Record a decision and optional rationale in history |

A new session accepts named steps immediately. Each start creates a fresh ID, even when another step has the same name. The CLI preserves surrounding spaces and treats names as inert text. Use `--` before a name starting with a dash. IDs are positive decimal integers up to 9223372036854775807.

```sh
step_id=$(wip step-start "Check links" --session-id "$session_id")
wip step-finish "$step_id" --outcome failed --session-id "$session_id"
retry_id=$(wip step-start "Check links" --session-id "$session_id")
wip step-finish "$retry_id" --outcome succeeded --session-id "$session_id"
```

Start prints the step ID. Finish prints the ID and outcome. Use `succeeded`, `failed`, `cancelled` or `interrupted`. Reporting a failed attempt is a successful command. The server timestamps both transitions and marks an interruption time as observed. Open steps survive restarts. Finish each step once in its original session.

Use `wip step-start "Review" --session-id "$session_id" --task-id 3 --json` only when task 3 already exists and is open in that session. Import a plan to create tasks. Starting or finishing a step leaves the task unchanged. Both JSON results include `session_id`, `project_id`, `step_id` and nullable `task_id`. Start adds `started_at`. Finish adds `finished_at`, `outcome` and `finish_observed`. Comments and decisions preserve the current approval.

### Report input

For `<report>`, pass one JSON object as a quoted argument or use `-` to read it from stdin. Send the object as `params.report`. The `--json` flag controls output only.

| Command | Required fields |
| --- | --- |
| `task-check`, `session-verify` | `reporter`, `revision`, `name`, `outcome` (passed, failed or invalidated), `started_at`, `finished_at` |
| `task-handoff` | `reporter` and arrays of strings for `done`, `remaining`, `decisions`, `uncertainties` |
| `session-review` | `reporter`, `revision`, `decision` (approved or changes_requested) and a `findings` array of strings |

For a check, use a valid actor name for `reporter`, the positive integer revision of the current plan and a nonblank `name`. Supply both times in RFC 3339 with a zone and up to six fractional digits. The server stores UTC. Equal times are valid. The finish must be at or after the start. Optional strings include `source_revision`, `source_digest`, `command` and `notes`. The optional `evidence` array preserves the supplied strings and order. Notes and references can contain tabs and LF or CRLF line breaks. Use each key once. Unknown fields, nulls, unsafe controls and trailing documents are errors.

`task-check` requires a current open task. It accepts a report during a block or claim and advances the task version. `session-verify` accepts reports before tasks close. Both work during a pause and on pending or rejected plans. Both require an unfinished session. Neither changes approval, task progress or open steps.

For a criterion, include its positive integer `criterion_id` in the `task-check` report. The ID must appear on that task in the current revision. Give the report a descriptive name. The ID follows the report in the acknowledgement, latest results and history. A renamed retry replaces the result for that ID. A report without an ID covers a named check only, even when both names match. Use `session-verify` for session checks without a criterion ID.

A successful command confirms the scope, outcome, reporter and finish time. JSON includes `session_id`, `project_id`, `revision`, `event_id` and the four summary fields. Task results also include `task_id` and `version`. A pass or failure creates a finished step with the supplied times and outcome `succeeded` or `failed`. The confirmation includes its `step_id`. An invalidation requires a current pass or failure for the same check name or criterion ID in the same scope. It records both times without creating a step. A reported failure still exits with code 0.

```sh
wip task-check 3 --session-id "$session_id" \
  '{"reporter":"Ada","revision":1,"criterion_id":1,"name":"The second link stays highlighted while visible.","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z"}'
wip task-check 3 --session-id "$session_id" \
  '{"reporter":"Ada","revision":1,"name":"Check the highlight and counter through the reader UI.","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z"}'
wip session-verify --session-id "$session_id" - <<'REPORT'
{"reporter":"Ada","revision":1,"name":"go test ./...","outcome":"failed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z","notes":"One assertion failed","evidence":["/missing/test.log","https://example.invalid/run/42"]}
REPORT
```

A handoff requires all five keys exactly once. Use a valid actor name for the reporter and empty arrays where appropriate. Preserve item text and order. The CLI accepts UTF-8 input up to 8 MiB from stdin. The encoded RPC request and task details must also fit their response limits.

```sh
wip task-handoff 3 --session-id "$session_id" - <<'REPORT'
{"reporter":"Ada","done":["Recorded the selection"],"remaining":["Check resize"],"decisions":[],"uncertainties":[]}
REPORT
```

```sh
wip session-review --session-id "$session_id" \
  '{"reporter":"reviewer","revision":2,"decision":"changes_requested","findings":["Cover the resize case."]}'
```

## Decisions and evidence

The server uses the same decision for `session-next` and the stage in `session-status`. Each query reads the latest saved revision, including pending and rejected revisions. Paused and finished sessions remain readable.

Evaluate `session-next` using only stored records. Return the same decision until those records change. Use this order.

1. Report a finished session or recommend `session-resume` for a paused one. Otherwise request a missing plan, corrections to a rejected plan or approval of a pending revision.
2. In an approved plan, skip closed and blocked tasks. Continue an eligible live claim with its holder, resume a task with a handoff or start an open task, in that order. Break ties in saved order. A named step alone has no effect on selection. A handoff does not create a block. When no task is eligible, report the blockers and direct the agent to task details.
3. When all tasks are closed, request outstanding session checks, then the required review. Route unresolved findings back to corrective work.
4. Recommend `session-finish` when the stored plan approval, final check reports and required review satisfy the recorded criteria. Preserve the final reports with the completed session.

Bind approval to the plan's requirements, task definitions and acceptance criteria. Changing those requires a new approval. Updating progress leaves the approval intact.

Once all tasks in an approved plan are closed, the server recommends `verify` while any required session check remains pending. It recommends `review` once they all pass or when the plan has no required session checks. Review findings and session completion remain planned.

Agents run checks outside `wip`. The `task-check` and `session-verify` commands accept reports. Store the check name, outcome, reporter, relevant task or session, plan revision and step times. Preserve any supplied source revision, digest or evidence reference as metadata. Commands and references in a report are inert text.

- Each nonblank top-level item in a shared or local Checks list names one required session or task check. Drop the list marker, trim and fold whitespace on both sides and preserve case and inline Markdown. Repeated names count once. Extra reports remain visible.
- Use the last committed event for each check or criterion in its session, revision and scope. Task checks apply only to their own task. A missing, failed or explicitly invalidated report leaves that check pending. A fresh revision starts without applicable results.
- Keep all previous reports in history, including reports that an agent has superseded.

Only an agent can report an external source change. An edit outside `wip` alone never changes a session's status.

## Retrospective analysis

The current build records successful session creation, plan imports, decisions and step transitions. It records all attributable attempts on task claims, completions, blocks, unblocks, handoffs, task and session check reports, history and the four agent queries. [WIP-22](tasks/WIP-22-command-tracking.md) covers other commands, client rejections and interruption recovery.

Use `wip session-history --session-id "$session_id"` for the workflow timeline. Add a task ID to select events for that task. Event IDs keep the order stable when times tie. The timeline retains earlier handoffs, block reasons and every check report after task retirement or restart. Check events include `recorded_at` and the complete `check_report` with both supplied times and any evidence. The command log contains only invocation metadata. Both views work without a plan and after session finish. A numeric filter with no matching records returns an empty collection.

The first release will track every command within a session automatically, starting with the successful `session-start`. Include reads, rejected attempts, errors, retries and commands issued while paused or after completion. Keep the [invocation log](ARCHITECTURE.md#command-tracking) available across restarts. Recording a call never advances work, changes approval or influences `session-next`.

```sh
wip session-history --session-id "$session_id" --commands
wip session-history 3 --session-id "$session_id" --commands --json
```

With `--commands` (`params.commands=true`), return the ordered calls and a summary for the selected session or task. Show counts by command and outcome, total server processing time and response bytes. Keep client validation times separate and omit unknown values from sums. Use the log to see how many queries preceded a claim and where attempts failed. The JSON result contains `commands.rows`, `commands.work` and `commands.other`. Plain history returns `events`. Both include the project and session IDs and any selected task ID.

Return only calls with an invocation ID earlier than the current query. Keep earlier retrospective queries and activity after session completion visible in the log but separate from work totals.

A successful `task-check` can record a failed check. Use linked workflow events and step times alongside the call data to assess progress. Processing time and response size alone cannot establish how much effort the agent spent.

## Human workflow

Open the [local dashboard](../README.md#follow-work-in-the-browser) and follow a session UUID to open its details. The index groups sessions by exact project ID and shows the most recent activity first. The session page updates after committed changes. If the browser disconnects, it keeps the last view and refreshes on reconnect. After a server restart, check the endpoint with `wip server-state`.

Expand **Session details** for the issue, worktree and timestamps. Expand a task for its requirements, criteria, examples, checks, attempts and latest handoff. The page shows the current recommendation and distinguishes plan approval from review. The session panel and task details show current agent reports. The timeline includes each attempt and its evidence. Review findings await [WIP-13](tasks/WIP-13-session-review.md). Times use the browser's local zone with the exact UTC instant available on hover.

Select **Full plan** to open the latest revision in a new tab. Pick a numbered revision to keep that selection when a new plan arrives. Use **Timeline** to follow events in recorded order. Select a task to filter events and switch to **Commands** to inspect recorded calls and totals for the same task. Refresh the browser to see newly logged reads. The [command log](#retrospective-analysis) currently covers a subset of commands. Browsing leaves session records and invocation counts unchanged.
