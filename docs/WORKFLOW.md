# wip — Work in progress

`wip` helps a coding agent resume a feature from a short, reliable description of what to do next. A person can follow the same work in a browser, inspect the full plan and see which checks support a completion claim.

This document defines the first release behavior for the [implementation tasks](TASKS.md). See the [architecture](ARCHITECTURE.md) for the JSON-RPC contract, the [technology stack](STACK.md) for implementation choices and the [original proposal](../README.md#original-proposal) for background.

## Current CLI

Use `wip --help` for the command list and `wip <command> --help` for flags. The [installation guide](INSTALL.md) includes a complete example. Use the [discovery commands](#finding-a-session) to find a UUID, then pass it as `--session-id` to every [session command](#session-commands). Only `session-start` creates a session. It requires `--project-id`, `--issue`, `--branch` and `--working-tree`.

All commands accept `--json`. Help exits with code 0. Bad arguments, including missing required values, repeated flags and blank filters, exit with code 2. Positive decimal IDs may range from 1 to 9223372036854775807. Runtime failures such as an unknown session or unreadable file exit with code 1. Errors go to stderr with empty stdout. When a command needs an absent server, the CLI suggests `wip server-start`.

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
- `wip password-clear` removes the private file immediately, even if its contents are invalid. It succeeds when the file is absent. Anyone who can reach the loopback port can read sessions, approve plans and delete sessions after an unprotected start.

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

Record `started_at` and `finished_at` for sessions and every step. Store UTC instants as integer microseconds since the Unix epoch and expose RFC 3339 timestamps in the CLI and API. Display browser-local dates and times with the exact UTC instant on hover. Only open records can have a null finish time. An instantaneous action can start and finish at the same instant.

Failed, cancelled and interrupted attempts retain both timestamps. If the end of an interrupted attempt is unknown, record when the interruption was detected and label that time as observed. A retry gets a new step ID. Order events by a persistent sequence when timestamps tie.

## Finding a session

Discovery groups sessions by exact project ID. Within each project, sessions appear in descending activity order with the UUID breaking ties. JSON returns arrays, including an empty array for no matches.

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

The text report shows the first nonblank line of the issue, trimmed and abbreviated after 120 Unicode characters, followed by the state, workflow stage, progress, blocked count, reason, project, branch, worktree and UTC timestamps. Activity starts at session creation and advances on successful plan imports, decisions, task writes, session check reports, notes and step transitions. Reads, rejected commands and restarts leave it unchanged. The JSON result includes the full original issue and both identifiers. Keep the UUID to retrieve the same data after a restart.

Import a plan and save a standalone preview for review.

```sh
wip plan-validate --session-id "$session_id" currentwork.md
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

- `session-status` includes the full issue and a `workflow` object with `revision`, `approval`, `stage`, `completed`, `total`, `blocked`, `reason` and `latest_reports`. The array lists the latest session reports for the current revision, newest first. With a verified checkpoint, it includes only reports since the last source change. Use `session-history` for earlier snapshots and late reports. Each summary contains `name`, `outcome`, `reporter` and `finished_at`. If the encoded workflow exceeds its 8192-byte allowance, the server keeps whole summaries from the start of the list and returns `omitted_reports` and `reports_hint` with `session-history`. When escaped draft feedback and a blocker share the budget, status can shorten the feedback to keep the blocker and its recovery command visible. Read the full feedback with `plan-preview` and the full blocker with `checkpoint-show`.
- `session-next` uses the plan title or the issue goal, gives the revision, approval and progress, and returns `action`, `actor`, `reason`, `task_id` and `summary`. The last two fields are null for actions without a task.
- `task-list` returns the revision, approval and ordered `tasks` with `task_id`, `status` and `summary`. Closed tasks take precedence over blocks, then active claims and open work.
- `task-show` includes the selected task, `version`, `details`, `shared_requirements`, `requirements`, `examples`, `criteria`, `session_checks`, `checks`, `claim`, `block_reason`, `unmet_prerequisites` and the latest `handoff`. When task reports exist for this revision, `latest_reports` includes their summaries in descending event order. Requirements and criteria carry `id` and `text`. A claim includes `actor` and `step_id`, even under a block. Missing optional values are null and empty collections are arrays.

Pause, block, dependency and handoff records influence these reads.

### Session context

Run `wip session-context --session-id "$session_id" --json` to resume work. The server reads one snapshot of the session. The response includes project and checkout identity, session state, revision, approval, draft, progress and the same action, actor and reason as `session-next`. With no plan, revision and approval are null.

The `task_id` is the recommendation. The `task` object shows the selected task, version, status, claim, block reason and unmet prerequisites. It defaults to the current review or delivery task, the recommended task or the first live claim, including during a pause. When none applies it is null. Use `--task-id N` to select another current task without changing the recommendation. Read `task-show` for the full contract and reports.

The `checkpoint` object gives its event ID, revision, base commit and snapshot identifiers. Compare its revision with the active plan before using it. The `source` pair identifies the current source for final checks, if known. Read `checkpoint-show` for evidence and recovery details.

The `checks` object gives distinct required and pending counts and the first outstanding check in plan order, even while a task is active. The first entry is null when no check is pending. A passing report for a shorter name or another source does not satisfy the requirement. Use the [approved check names](#required-checks) when reporting.

The context lists up to three claims, blockers and unmet prerequisites in each list. The corresponding `omitted_*` counts indicate additional entries. Long values end in an ellipsis and `truncated` identifies abbreviated fields. Consult the full queries before using abbreviated identifiers for a write.

Choose a view to read extra facts from that same transaction. The compact response is unchanged when you omit `--view`. With a view the added `view` object is empty until approval. A draft leaves the approved contract in force. A view can also be empty when no task or current delivery applies.

```sh
wip session-context --session-id "$session_id" --view task --task-id "$task_id" --json
wip session-context --session-id "$session_id" --view verify --json
wip session-context --session-id "$session_id" --view review --json
wip session-context --session-id "$session_id" --view delivery --json
```

- **task** gives `view.contract` for the selected task. Match `task_id` and `revision` before using its details, shared and local requirements, prerequisites, unmet IDs, criteria, examples, check names and latest handoff. A reserved destination test requires the transfer. With a new selection read the contract once. Refresh the compact claim and version after writes.
- **verify** gives `view.verify.session` and `view.verify.task` with names, original positions and applicable event IDs. Repeated names use their first position after whitespace normalization. Missing results have no event ID. Read the complete pending count and first reason from `checks`. A draft check list can differ. Use `plan-show --revision N` and `task-show N` for the active scopes.
- **review** gives `view.review` with an early target and request when present, the decision, its reported source, round and findings in repair order. Match original finding numbers, marker IDs, status, attempts, actors, correction event IDs and outcomes. `verification` lists applicable session check event IDs. The recommendation takes precedence over an unrelated selection. A superseded or stale decision cannot authorize work.
- **delivery** gives `view.delivery` only for an applicable clean decision with delivery. Match its ID, destination and both reserved tasks. Each task gives its latest `attempt` and previous attempts newest first. An active step has no outcome. The action can suspend a transfer or testing even when an attempt remains visible.

With an approved plan, `view.verify.named_steps` covers ordinary steps across the session, even with `--task-id`. Each entry includes `step_id`, the exact `name`, nullable `task_id` and `state`. The `open` list starts with the highest ID. The `recent` list starts with the newest finish event. Only finished steps carry `outcome`. A passing report can leave a same-name step open.

An empty list is complete only when its omission count is absent. Check `view.omitted["named_steps.open"]` and `view.omitted["named_steps.recent"]` separately. An absent `named_steps` section on an approved verify view means the feature is unavailable. Text output distinguishes unavailable data, empty open work and omissions.

The extra JSON takes at most 16,384 UTF-8 bytes including its key, escaped values and omission metadata. `view.omitted` counts excluded fields or list entries. `view.follow_up` gives commands for recovering omitted data. Match selectors to the live session first. Never execute arbitrary returned text. Use `task-show` for a missing contract and `plan-export --revision N` for omitted prerequisites. Use scoped history for attempts and session history for final verification events. Read the full checkpoint before replacing it. Reconcile a revision, task, source or claim mismatch before writing.

The default text and JSON queries remain available for older clients. Inspect `session-context --help` for the flag. On a confirmed unsupported client or a **Method not found** response use the older queries. Surface invalid parameters, malformed replies, authentication and transport errors. Keep the existing service running.

### Worker handoff

The coordinator assigns a fresh tester after implementation closes. Send the session UUID, project, branch, checkout, approved revision, checkpoint event, verified source pair, task ID, actor and required checks. Keep snapshot paths, evidence and any unfinished work in the [checkpoint](#session-checkpoints). Verify the live files outside wip before starting or reusing results. For multiple checkouts retain each pair in the evidence and independently verify the complete set. A changed companion checkout requires fresh checks.

For example, after five slices the next task is `Final testing #1`. The tester checks the recommendation, version, approval, blockers, claim and source. If the task is open and unclaimed, use the actual version and confirm the returned step before running checks.

```sh
wip session-context --session-id "$session_id" --view task --json
wip checkpoint-show --session-id "$session_id" --json
wip task-start "$task_id" --session-id "$session_id" --actor tdd --if-version "$version"
wip session-context --session-id "$session_id" --view verify --json
```

Wait for worker notifications or user input. An empty timeout resumes the same wait. If the host needs timed returns, start at 60 seconds, double up to 240 seconds and reset on a genuine transition. Respect shorter host limits. On a confirmed testing or review start, share the session link and task or marker ID. Surface failures and decisions promptly.

For each transition match the UUID, revision, owner, task or marker, attempt, verified source and recorded result. Ignore duplicates and stale notices. A delayed completion from a replaced tester leaves the current claim intact. See the [quiet verification example](tasks/WIP-79-idle-coordination.md).

A matching actor name alone cannot identify the original worker. If testing stops after `Pages` passes, retain that event, the unfinished `Layout` check and the current step in the handoff. Confirm the owner stopped before releasing that step as `interrupted`. The replacement checks the latest handoff, claims a new step and continues with `Layout`. For a lost reply compare the attempt, report and source with history before retrying. Record failures and preserve previous results. Require zero pending checks on the verified source before closing testing.

For corrections read the review view. If the repair order is finding 2 then 1, match the decision and the completed marker for 2 before starting 1. After the last final fix use [repeat final testing](#repeat-final-testing). For early repairs use a named batch step. Confirm the fresh independent decision before delivery. The tester checks the successful transfer and destination files before starting destination testing. See the [isolated example](tasks/WIP-69-worker-handoff.md).

Before a named verification start, retain the complete open set and confirm the session, approval, scope, source and ownership. After the start, read the verify view again. Match the returned ID, exact name and task scope. If the reply was lost, require one controlled start, unchanged selectors and complete open sets. Identify exactly one new matching ID. A name alone cannot establish ownership. After finishing, confirm that ID and outcome in `recent`.

For missing facts, relevant omissions, competing starts or a confirmed older installation, compare retained evidence with `session-history --json` in the same session. Pass the task ID for task scope. Match `step-started` and `step-finished` by scope and step ID. Check event order and invocation IDs. A claim pairs `task-started` with `step-started` in one invocation. Ordinary events lack the step name and owner. Stop if evidence leaves any doubt. Surface malformed data, transport, authentication and parameter errors. Never retry a mutation automatically.

Compare two private WIP-69 captures with the [handoff replay command](tasks/WIP-72-handoff-replay.md#compare-two-captures). Check each trial against all 67 expected reads before comparing its replies.

On an older installation use `session-status`, `session-next`, `checkpoint-show`, `task-list`, `task-show`, `check-list`, `plan-show --revision N` and scoped `session-history` as needed. Match the complete selectors, approval, source, active claim or attempt and pending reports. Stop if any required fact is missing. A draft, blocker, wrong owner or stale source suspends pickup.

### Build and validate a plan without a file

Run `wip server-start`, then use these commands from an empty directory. The working tree can be absent. The example creates two tasks and uses the revision returned by validation for the preview and approval.

```sh
session_id=$(wip session-start --project-id reader --issue "Improve navigation" \
  --branch demo --working-tree "$PWD/missing")
run_plan_command() { wip "$@" --session-id "$session_id"; }

run_plan_command plan-edit --goal "Preserve selection" --description "Resize only"
run_plan_command task-add --summary "Prepare fixture"
run_plan_command task-add --summary "Resize dialog"
run_plan_command dependency-add 2 --requires 1
run_plan_command requirement-add "Keep links distinct"
run_plan_command requirement-add "Use the second link" --task-id 2
run_plan_command criterion-add 2 "Second link stays selected"
run_plan_command example-add 2 '│  First   Second │
│  Enter to open  │'
run_plan_command example-add 2 '│ First  │
│ Second │'
run_plan_command check-add Focused --task-id 2
run_plan_command check-add Suite

run_plan_command plan-validate
```

The result shows revision 11 as pending. Task 2 requires task 1, criterion 1 and the focused check. The session requires the suite. Review the goal, constraints and examples in the preview. Record approval only after the owner accepts that revision.

```sh
revision=11
run_plan_command plan-preview --revision "$revision"
run_plan_command plan-approve --revision "$revision"
run_plan_command task-start 1
run_plan_command task-done 1
run_plan_command task-start 2
```

Task 2 needs separate passing reports for the criterion and the named check. The following sample reports use illustrative times and source IDs. Substitute the results of your own checks.

```sh
run_plan_command task-done 2  # Rejected until criterion 1 has a passing report.
run_plan_command task-check 2 '{"reporter":"Ada","revision":11,"criterion_id":1,"name":"Selection","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:01:00Z","source_revision":"base","source_digest":"A"}'
run_plan_command task-done 2  # Rejected until Focused passes.
run_plan_command task-check 2 '{"reporter":"Ada","revision":11,"name":"Focused","outcome":"passed","started_at":"2026-12-27T09:01:00Z","finished_at":"2026-12-27T09:02:00Z","source_revision":"base","source_digest":"A"}'
run_plan_command task-done 2
run_plan_command session-finish  # Rejected while Suite is missing.
run_plan_command session-verify '{"reporter":"Ada","revision":11,"name":"Suite","outcome":"passed","started_at":"2026-12-27T09:02:00Z","finished_at":"2026-12-27T09:03:00Z","source_revision":"base","source_digest":"A"}'
run_plan_command session-review '{"reporter":"Lin","revision":11,"decision":"approved","findings":[],"source_revision":"base","source_digest":"A"}'
run_plan_command session-finish
run_plan_command session-next
```

The last command reports a finished session.

## Session commands

Every command below requires `--session-id <session_id>`. The CLI passes this value as `params.session_id` on every call. Task numbers are local to that session. Examples use task 3. Use `--json` for machine-readable output with `session_id`. The usage summary and list omit the project label. Reject missing or unknown session IDs even if only one session is open.

### Session state

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `session-status` | `session.status` | Goal, stage, progress, blockers and latest reported results |
| `session-stats [--stage KEY] [--page N]` | `session.stats` | [Statistics](#session-statistics) for time, attempts, reviews and command activity |
| `session-export` | `session.export` | Save a [session report](#session-export) with the plan, progress and review evidence |
| `session-pause [--actor <name>] [--reason <text>]` | `session.pause` | Pause work and retain the current task, claims and open steps |
| `session-resume [--actor <name>]` | `session.resume` | Continue the same session and preserve existing blockers |
| `session-context [--task-id N] [--view task\|verify\|review\|delivery]` | `session.context` | Compact handoff, claim, checkpoint and outstanding checks |
| `session-next` | `session.next` | One action, who can take it and why, or an explicit blocked or complete result |
| `session-history [<task_id>] [--commands]` | `session.history` | Workflow events by default. Use `--commands` for the [invocation log and summary](#retrospective-analysis) |
| `checkpoint-patch -` | `checkpoint.patch` | [Update selected checkpoint fields](#partial-checkpoint-updates) |
| `checkpoint-set <report>` | `checkpoint.set` | Save a [session checkpoint](#session-checkpoints) |
| `checkpoint-show` | `checkpoint.show` | Recover the latest checkpoint and review |
| `session-verify <report>` | `session.verify` | Store one agent check result for the session |
| `check-batch - [--task-id N --if-version N]` | `check.batch` | [Submit related reports](#batch-check-reports) |
| `session-review <report> [--delivery <destination>]` | `session.review` | Record a review decision and associated findings |
| `task-review <task_id> <report>` | `task.review` | Request or answer an early review of a verified task |
| `correction-add <report>` | `correction.add` | Describe the ordered fixes for a review |
| `correction-check <report>` | `correction.check` | Report a focused regression check for one correction |
| `session-finish` | `session.finish` | Recheck completion conditions and close the session |

While paused, allow reads and ordinary check reports about ongoing work. Reject new reviews, corrections, task and step starts, task reopening, task completion and session completion. A finished session cannot be resumed. Pause and resume default to the actor `agent`. History records the actor, time and optional pause reason.

### Reported usage

Usage is optional. Only submit measurements from a dedicated source you have permission to read. The companion skills checkout documents its opt-in adapter in `docs/worker-usage.md`. The app accepts counters and attribution through the CLI. Keep prompts, reasoning, credentials, paths and source text out of every field. Choose opaque labels for the actor, worker and sample.

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `usage-add <report>` | `usage.add` | Save one request or coverage gap and return the revision and replay status |
| `usage-summary` | `usage.summary` | Show whole-session totals, coverage, peaks and grouped usage |
| `usage-list` | `usage.list` | Page samples or groups, or look up one worker and sample |

Use an active revision. Submit before `session-finish`, including during a pause or after task closure. Exact retries are safe even after finish. The server identifies each sample by session, worker and sample ID. A changed report for the same key conflicts. A second worker may reuse a sample ID. Retries, conflicts and reads leave workflow state and recorded work time unchanged.

The report is one JSON object of at most 4096 bytes. Pass it as a quoted argument or use `-` for stdin. Send only these fields.

- `actor`, `worker_id` and `sample_id` are required ASCII labels. Use 1–64 letters, digits, underscores or hyphens.
- `revision` is the positive active plan revision. `observed_at` is an RFC 3339 timestamp with a zone and up to six fractional digits. The server normalizes it to UTC.
- Optional positive `task_id` and `step_id` must belong to this session and agree. The server infers the task from a scoped step. Omit both for session-only work.
- Optional `stage` is one of `implementation`, `focused_checks`, `full_verification`, `independent_review`, `corrections`, `transfer`, `destination_testing` or `unclassified`. The default is `unclassified`.
- For one request, supply integer `input_tokens` and `output_tokens`. Input includes cached input. Output includes reasoning once. Optional `cached_input_tokens` must be at most input. Each counter ranges from zero to one billion.
- For a coverage gap, replace all counters with `reason`. Use `missing_counters`, `excluded_worker`, `malformed_input`, `ambiguous_jump`, `interrupted`, `unavailable`, `unverified_reset`, `parent_rollup` or `inherited_baseline`.

The following example uses a session with active revision 1. The first request belongs to task 6 and step 410. Substitute existing IDs or omit both selectors for session-only work.

```sh
wip usage-add --session-id "$session_id" - --json <<'REPORT'
{"actor":"tdd","worker_id":"worker-a","sample_id":"request-42","revision":1,"task_id":6,"step_id":410,"observed_at":"2026-01-02T10:00:00Z","input_tokens":386008,"cached_input_tokens":13184,"output_tokens":37}
REPORT
wip usage-add --session-id "$session_id" '{"actor":"review","worker_id":"worker-b","sample_id":"second","revision":1,"observed_at":"2026-01-02T10:01:00Z","input_tokens":1000,"cached_input_tokens":900,"output_tokens":10}'
wip usage-summary --session-id "$session_id"
wip usage-list --session-id "$session_id" --worker-id worker-a --sample-id request-42 --json
wip usage-list --session-id "$session_id" --group worker --offset 20 --limit 20
```

The two requests give 387008 input, 14084 cached, 372924 uncached and 47 output. The cache share is 14084 / 387008, about 3.64%. The largest input is 386008. The largest known uncached request is worker-a / request-42 with 372824 uncached tokens.

Only requests with a known cache counter contribute to cached and uncached totals. Subtract cached from input for each measured request. Divide the sum of cached tokens by the measured input sum. A zero denominator leaves the share unknown. A measured zero stays visible. Coverage includes measured requests and input volume. Gaps contribute to coverage counts only. Unreported workers are unknown.

The summary includes up to 20 groups per actor, worker, task, reported stage and excluded workers. Groups sort by descending input then label. The five largest known uncached requests sort by uncached input, then worker and sample IDs. The ranking is marked partial when reports have gaps or missing cache counters. The list returns samples in insertion order. Use `--group actor`, `worker`, `task`, `stage` or `excluded` to page groups. Use a zero-based offset and a limit of 1–100, default 20. Each page keeps the whole-session totals. An exact lookup uses both IDs without grouping or an offset.

JSON acknowledgements include `replayed`. The summary returns `usage: null` for an existing session without reports. The list returns `totals: null` in that case. The session export covers workflow evidence. Open **Reported usage** on Session or Statistics for the same bounded summary and coverage.

### Session export

Save a paused or finished session before removing its worktree. The export works at any stage.

```sh
wip session-export --session-id "$session_id" > session.md
wip session-export --session-id "$session_id" --json > session.json
```

The Markdown report shows the active plan, ordered task states, latest handoffs, blockers, decisions and next action. It labels a pending or rejected draft separately. Use `plan-export` to get a plan for reimport. The report displays paths, commands and URLs as literal text. It contains agent reports and excludes the invocation log, credentials and files behind references.

JSON uses `null` for a missing `plan` or `checkpoint`. The checkpoint keeps its own revision, snapshot references and verified digest. The `earlier_revision` flag identifies a checkpoint from a previous plan. The `next` object includes the outstanding draft, if any.

Read `evidence` in event order. A current task check can still support a closed task on an earlier source. The current final suite and approval follow the session source rules. Earlier entries retain review findings, corrections and superseded results. Check `active_corrections` for outstanding fixes. Oversized exports fail with a diagnostic on stderr and empty stdout.

### Plan revisions

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `plan-import <file> or --stdin` | `plan.import` | Import a new plan revision |
| `plan-edit [--goal <text>] [--description <text>]` | `plan.edit` | Set the plan goal or its description in a new pending revision |
| `plan-validate [file or --stdin]` | `plan.validate` | Inspect the stored plan or a Markdown candidate and its required checks |
| `plan-draft` | `plan.draft` | Copy the approved revision into a new pending draft |
| `plan-discard --revision <n> [--actor <name>]` | `plan.discard` | Discard the current draft and resume its approved base |
| `plan-export [--revision <n>]` | `plan.export` | Render the stored revision as Markdown |
| `plan-preview [--revision <n>]` | `plan.preview` | Full plan with its revision and approval state |
| `plan-show [--revision <n>]` | `plan.show` | Goal, description, shared requirements and session checks |
| `plan-approve --revision <n> [--actor <name>]` | `plan.approve` | Record approval of the previewed revision |
| `plan-wait --revision <n> [--answers]` | `plan.wait` | Wait for approval or submitted answers on exactly this session and revision |
| `plan-reject --revision <n> --reason <text> [--actor <name>]` | `plan.reject` | Record the rejection and requested changes against that revision |

Run `wip plan-show --session-id "$session_id"` to read the scope used by `session-next` and `task-show`. Before the first approval, the command shows the current pending or rejected plan. After approval, it shows the approved scope and identifies any outstanding draft by revision and approval state. A session without a plan returns an error.

Use `--revision 4` to inspect revision 4 directly, including a discarded draft. A draft view includes the approved base as `active_revision`. With `--json`, the result includes `session_id`, `project_id`, `revision`, `approval`, `goal`, `description`, ordered `shared_requirements` with `id` and `text`, and distinct normalized `session_checks` in first appearance order. The default view includes `draft` with `revision` and `approval` when a proposal awaits a decision or revision.

Use `plan-edit` to record the agreed scope before adding tasks. In a session without a plan, supply a goal to create revision 1 with no tasks. The first `task-add` preserves that scope and creates revision 2.

```sh
wip plan-edit --session-id "$session_id" --goal "Preserve link selection on resize" \
  --description "Keep the selected occurrence visible.
Leave navigation shortcuts as they are."
wip task-add --session-id "$session_id" --summary "Track the selected occurrence"
wip plan-preview --session-id "$session_id" > review.html
```

Supply at least one field. Use a nonblank single line for the goal and put the multiline description under the goal heading. Omit a field to keep its value or pass `--description=` to clear the body. The server rejects text that would add a task or change another section on reimport. The command prints the revision and `pending`. After approval, an edit creates a draft. `session-next` uses the approved goal until the owner approves the draft. Changing only these fields preserves completed tasks, IDs and dependencies. `session-status` still reports the original issue.

With a filename, validation and import read a regular file, including a bare filename. Use UTF-8 text up to 1 MiB with LF or CRLF line endings and optional tabs. The CLI and server reject blank text, malformed UTF-8 and unsafe control characters. Import prints its new revision number. Both views write to stdout and default to the latest revision. Export produces Markdown. Preview produces standalone HTML with links and images shown as inert text. Use `--json` for the identifiers, revision, approval state and selected document.

Run `wip plan-validate --session-id "$session_id" --json` to see the latest visible revision and its approval state. A pending or rejected draft takes precedence until discarded. The result includes `active_revision` for the approved base of a draft and `requires` for each task with prerequisites. An empty task list is valid. Missing checks appear as empty arrays in JSON and as `none` in text. A session without a plan returns an error.

If a draft without questions removes a task with an unfinished step on the approved plan, validation identifies the task and exits with code 1. Finish the step and validate the same revision again. Approval checks for open steps again because work can start after validation.

Use the reported `revision` with `plan-preview --revision` and `plan-approve --revision`. A later edit supersedes that revision. Validation reports readiness independently of approval and leaves workflow state intact.

To wait for approval in the dashboard, Codex shares the numbered **Full plan** link under `/dashboard/session/<session_id>/plan?revision=<revision>` on the current server. Run one command for the same UUID and revision.

```sh
wip plan-wait --session-id "$session_id" --revision "$revision" --json
```

The process keeps stdout empty while the plan is undecided. An active approval returns immediately. Exit code 0 prints one JSON object with the matching `session_id`, numeric `revision` and `"decision":"approved"`. In text mode these values appear on a single line. Check all three before running `wip session-next --session-id "$session_id"`. Do not run `plan-approve` again.

Rejection, discard, supersession, deletion or a connection failure exits nonzero. Read stderr for the reason and any rejection feedback. An interrupted wait grants no approval. After restarting the server, repeat the same wait to recover a stored decision.

### Ask questions before approval

Use one session for the discussion and implementation. Explain the decision and its consequences. For example, SQLite supports transactions, while a JSON file is easier to inspect manually. Ask where to store settings and whether to migrate existing data.

Save this as `questions.md`. A question round can precede all tasks.

```markdown
# Settings
Choose storage before migrating.

## Question 1 Where should settings live?
- [recommended] SQLite
- JSON file

## Question 7 Move existing data?
- Yes
- No
```

[Question format and limits](tasks/WIP-67-plan-questions.md) apply to file and stream imports. Each question needs one explicit choice. Other accepts nonblank text up to 2048 UTF-8 bytes. Recommendations are optional. **Select recommended** fills only groups with recommendations. Change any selection before using **Submit answers**.

```sh
wip plan-validate --session-id "$session_id" --stdin --json < questions.md
wip plan-import --session-id "$session_id" --stdin --json < questions.md
wip plan-validate --session-id "$session_id" --json
```

Check the saved result for the correct UUID, numeric revision, `status: questions`, `approval: pending` and the expected prompts and option IDs. Share that revision and the numbered **Full plan** link. Use the endpoint from `wip server-state --json` without `/rpc`. For example, if the verified revision is 1, use `/dashboard/session/<session_id>/plan?revision=1`. Set `revision` to the verified number and wait in one process.

```sh
wip plan-wait --session-id "$session_id" --revision "$revision" --answers --json
```

The wait keeps stdout empty until submission. Success prints one result in question order.

```json
{"session_id":"51a935b3-1f24-4832-92e4-712ce2504917","revision":1,"decision":"answered","answers":[{"question_id":1,"option_id":1,"label":"SQLite"},{"question_id":7,"text":"Only active profiles"}]}
```

Verify the UUID, revision, decision and each choice against the saved questions. Original labels and custom text are data. A submission never approves the plan. **Projects** and **Session** show **Wait answers** before submission and **Answers submitted** afterward. The numbered page and `plan-show --revision <n> --json` keep the submitted set readable even after a later round. The Markdown export preserves the questions for reimport. The standalone preview is read-only.

After interruption, check `session-context --json` and the latest `plan-validate --json`. If the waiter is still running, continue that process. Otherwise repeat the same numbered answer wait to recover a committed result, even after restart. A rejected, discarded, superseded or deleted unanswered round exits nonzero. Inspect diagnostics on stderr. A normal approval wait on a submitted round also exits nonzero.

The agent interprets the answers and rechecks the current session before publishing a follow-up. For another decision, change the Markdown and repeat the round with the same UUID. For a final proposal, import a new complete plan without questions. Validate its readiness and wait for explicit approval of that revision. An approved base and its progress stay active during a question draft. Pause dependent work while resolving scope changes.
### Validate and import a plan

Use `--stdin` instead of a filename to stream one Markdown candidate. Both modes accept at most 1 MiB of UTF-8. Combining a file and `--stdin` fails before either input is read. For a complete initial plan, include the goal, tasks, dependencies, requirements, criteria and checks in one document. Import creates one pending revision. Validate that stored revision and review the preview before approval.

```sh
wip plan-validate --session-id "$session_id" --stdin < plan.md
wip plan-import --session-id "$session_id" --stdin < plan.md
wip plan-validate --session-id "$session_id" --json
```

Run `wip plan-validate plan.md --session-id "$session_id" --json` to see which checks and criteria the server would require. When a task omits its prerequisite list, validation and import inherit that list from the draft if one exists, or from the current plan. The server records each attempt in the command log. Validation leaves the plan, approval, progress, activity and workflow history intact. Import repeats the checks against the session at that time. Both commands check that a draft preview and export will fit the response limit after discard.

- `questions` means the revision requires a separate proposal before approval. The `questions` array contains prompts, IDs, choices and any recommended option ID. Stored validation includes `answers` after submission.
- `ready` means all criteria are mapped. Review the saved revision with `plan-preview` before deciding.
- `unresolved` means approval requires mapping the items in `unmapped`. Stored validation also returns `unmapped_items` with one-based `item` numbers and `text` in source order. Each number applies only to the reported revision. Follow the `diagnostic` to assign task IDs.
- Invalid input and runtime errors exit with code 1 and a diagnostic on stderr. Incorrect command arguments exit with code 2.

All three statuses exit with code 0. JSON includes `session_id`, `project_id`, `status`, `session_checks` and `tasks` in plan order. Each task has `task_id`, `summary`, `criteria` with IDs and text, and `checks`. Validation collapses whitespace in check names and lists each distinct name once per scope in order of first appearance. Case matters. An empty `session_checks` array appears as `Session checks: none` in text. An instruction to run `go test ./...` in task prose creates no required check. Place the command in a list under `## Checks` to require a session report.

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

Use one `#` goal and at least one `## Task <id> <summary>`. A goal or task can have a body. Before the tasks, use `## Requirement <id>` and at most one `## Checks` list. Within a task, use `### Requirement <id>`, `### Criterion <id>`, at most one `### Examples` section and one `### Checks` list. Named sections need content. Fenced examples preserve headings and checkboxes as text. IDs are positive decimal integers through 9223372036854775807. Task, requirement, criterion and example IDs are separate. Shared and local requirements share one ID space.

Each import creates a revision starting at 1, even when the file is unchanged. Edit an export and import it to reorder tasks or change their definitions. Keep IDs to preserve state and step references. New tasks start open. Removing a task reserves its ID when the change takes effect. Finish its open steps first. Earlier revisions remain readable after restart and session completion. Imports require an open session. Metadata in the file cannot choose a revision, grant approval or change a task's state.

For a first import, see [migrating a checklist](#migrating-a-checklist).

Every revision starts pending. The owner can record a decision against the latest revision of an open session. Use the revision shown in the preview. If a newer import supersedes it, preview the latest revision before deciding again.

```sh
wip plan-reject --session-id "$session_id" --revision 1 \
  --reason "Specify which occurrence stays selected." --actor reviewer
wip plan-preview --session-id "$session_id" --revision 1 > feedback.html
wip plan-approve --session-id "$session_id" --revision 1
```

Each decision prints the revision and state, such as `1 rejected` or `1 approved`. With `--json`, the commands return `session_id`, `project_id`, `revision` and `approval`. Before the first approval, the last decision wins. Preview shows the current rejection reason as escaped text. Export includes the state in its status comment. Approval clears feedback from the preview and preserves the rejection in history.

After approval, an edit or import starts a draft automatically. Use `plan-draft` to copy the approved revision explicitly when no draft exists. For example, with revision 1 approved, this creates revision 2 and adds a criterion in revision 3.

```sh
wip plan-draft --session-id "$session_id"
wip criterion-add 1 "Keep the original position" --session-id "$session_id"
wip plan-preview --session-id "$session_id" > draft.html
wip plan-reject --session-id "$session_id" --revision 3 --reason "Specify the position"
wip plan-discard --session-id "$session_id" --revision 3
```

Edits, imports and rule, example or dependency lists use the latest proposal. Preview and export show the proposal and its approved base. JSON adds `active_revision` to draft results. The dashboard, `session-status` and `session-next` show both the approved plan and a pending or rejected draft. JSON reports `draft` with its revision, approval and optional rejection reason. A pending question draft includes `question_state` with `answer` or `revise`, even during a pause. Task details, progress, claims, checks, reviews and checkpoints use the approved revision while you revise the draft.

Approve the exact draft to activate it against current progress. The server checks removals again, including steps opened during drafting. An approval or discard of a superseded draft fails. A rejected draft can be revised, approved or discarded. Discard restores the approved plan as the default view and retains earlier revisions and decisions in history. New revision numbers always increase.

The actor defaults to `owner`. Actor names identify the caller's reported attribution. Use nonblank UTF-8 without unsafe controls. Rejection requires a reason and allows tabs and LF or CRLF line breaks. Both fields preserve surrounding spaces. Use `--reason=<text>` or `--actor=<name>` for values starting with two dashes.

### Migrating a checklist

Use a titled checklist with top-level `- [ ]` and `- [x]` items under `## Implementation` or `## Ordered implementation`. The first import assigns IDs starting at 1 in file order. A checked item starts closed with an imported closure note and no check results. If a generated ID already belongs to a task, use explicit IDs.

```markdown
# Preserve link selection

## Shared constraints
- Keep navigation local.

## Acceptance criteria
- The second link remains selected.

## Required checks
- go test ./...

## Implementation
- [x] Prepare two identical links
- [ ] Resize the reader
  - Record the selected occurrence.
  - Check: Resize with the second link selected

## Checkpoint
The previous worker reported that the fixture is ready.
```

`Constraints`, `Shared constraints`, `Requirements` and `Shared requirements` become shared requirements. `Checks`, `Required checks` and `Session checks` contain session check lists. Use `- Task 2: ...` under `Acceptance criteria` or an indented `- Criterion: ...` under the task. An indented `- Check: ...` names a required task check. Two or four spaces work for these nested items. Fenced examples remain inert. Use `task-show 2` to inspect the effective rules. The preview and export retain other prose, mockups, fenced examples and the checkpoint as reported text. Imported notes never grant approval, create a passing report or record a review.

Use a level-two heading of `Acceptance criteria`, `Criteria` or `Acceptance criteria and examples` for criteria you want to assign. Other headings, such as `Agreed behavior and acceptance criteria`, keep the entire section as plan context. Check the numbered entries after import. A `Checkpoint` section also remains plan text. Use `checkpoint-set` to record a live handoff.

If ownership is unclear, the preview shows `Unmapped criteria` and approval fails. Ask for explicit task IDs. Run `plan-validate` without a file to see numbered items, including repeated bullets, subheadings and continuation lines. Use `criterion-map` with the item number, destination task ID and reported revision. Each assignment creates a pending revision and prints the new criterion ID. Run validation again after each assignment because the remaining items receive new numbers. A stale revision fails without changing the plan. Review the final proposal and approve it explicitly. For subsequent changes to a legacy file, reconcile its tasks against the exported IDs by identity. Retain the IDs of existing tasks, assign unused IDs to new tasks and preserve any prerequisite lists. The original file stays untouched.

```sh
wip plan-validate currentwork.md --session-id "$session_id"
wip plan-import currentwork.md --session-id "$session_id"
wip plan-validate --session-id "$session_id"
wip criterion-map 1 --task-id 2 --revision 1 --session-id "$session_id"
wip plan-validate --session-id "$session_id"
wip plan-preview --session-id "$session_id" > revised.html
wip plan-approve --revision 2 --session-id "$session_id"
```

### Task editing and dependencies

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `task-add --summary <text> [--details <text>] [--requires <task_id>]` | `task.add` | Append a task and return its stable ID |
| `task-add --review-task --summary <text> [--details <text>] [--review-id <event> --finding <n>]` | `task.add` | Track a [review round or correction](#review-tasks) on the approved revision |
| `task-add --testing-task --review-id <event>` | `task.add` | Register [repeat final testing](#repeat-final-testing) after corrections |
| `task-edit 3 [--summary <text>] [--details <text>]` | `task.edit` | Update the supplied fields, requiring at least one |
| `task-delete 3` | `task.delete` | Remove an inactive task from the plan while retaining its ID and history |
| `task-move 3 --position <n>` | `task.move` | Move task 3 to a one-based position without renumbering tasks |
| `dependency-add 3 --requires 2` | `dependency.add` | Make task 2 a prerequisite for task 3 |
| `dependency-remove 3 --requires 2` | `dependency.remove` | Remove that prerequisite |
| `dependency-list 3` | `dependency.list` | List direct prerequisites and their current states |

Use `--session-id` on every command. With no existing plan, ordinary `task-add` takes the goal from the issue and creates revision 1. If the goal contains unsafe control characters, use `plan-edit` with a safe goal first. The original issue stays intact. Later tasks append to the current plan. A summary is one nonblank line. Omit a field to preserve it or use `--details=` to clear details. Task positions start at 1. Removing the last task leaves an empty pending revision. Its export has a `<!-- wip: no tasks -->` marker for re-import into an existing plan. The next task gets a new ID above every previous task ID.

Use `task-add --summary "Resize dialog" --requires 1 --session-id "$session_id"` to append a task and its prerequisite in one revision. The prerequisite must exist in the current proposal, including a task added earlier in the same draft. The command returns the new task ID and includes the prerequisite as `requires` in JSON. Use `dependency-add` to add further prerequisites.

Remove dependencies involving a task before deleting it. Reject cycles, self-dependencies, duplicates and references to missing tasks. A task becomes eligible only when all prerequisites are complete and any manual block has been cleared. Individual edits carry dependencies forward. Exports include a `### Requires` list of prerequisite IDs under each dependent task. On import an explicit list replaces that task’s prerequisites. Omitting the list preserves the edges of a retained task, including when importing an older export. Use `dependency-remove` to remove the last edge. The server rejects a missing prerequisite even when the import omitted its task. `dependency-list` shows direct prerequisites by ascending task ID and includes their current status. Its JSON result contains `prerequisites` with `task_id` and `status` for each entry.

### Requirements and criteria

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `requirement-add <text> [--task-id 3]` | `requirement.add` | Add a shared or task-specific requirement and return its ID |
| `requirement-edit <id> <text>` | `requirement.edit` | Replace the requirement text |
| `requirement-delete <id>` | `requirement.delete` | Remove a requirement from the current plan |
| `requirement-list [--task-id 3]` | `requirement.list` | List all requirements or those applicable to task 3, including shared ones |
| `criterion-add 3 <text>` | `criterion.add` | Add an acceptance criterion to task 3 and return its ID |
| `criterion-map <item> --task-id <id> --revision <n>` | `criterion.map` | Assign one numbered item from stored validation and return its criterion ID |
| `criterion-edit <id> <text>` | `criterion.edit` | Replace the criterion text |
| `criterion-delete <id>` | `criterion.delete` | Remove a criterion from the current plan |
| `criterion-list 3` | `criterion.list` | List task 3's acceptance criteria |

Requirement and criterion IDs are stable within the session. New IDs exceed previous IDs of the same kind, including deleted entries. With no task filter, `requirement-list` returns the shared requirements followed by local requirements in plan order. A task filter keeps shared and matching local requirements. The `requirements` and `criteria` arrays contain `id`, `text` and `task_id` for local entries. Shared entries omit `task_id`. Lists preserve approval and create no workflow events.

Each successful edit creates one pending revision and one history event. The previous revision and its reports remain available. Review the new plan with `plan-preview` or `plan-export` and approve it before implementing the proposed changes. The editor accepts up to 1 MiB per text field and rejects changes that would alter the structure of the exported Markdown or exceed the 8 MiB limit for previews or exports. The server checks affected task details before the changes take effect.

Creation prints the new ID. Other edits print the revision and `pending`. With `--json`, edits and lists return `session_id`, `project_id`, `revision` and `approval`. Edits include the affected `task_id`, `requirement_id`, `criterion_id` or `example_id` and the prerequisite ID as `requires` for dependency changes. RPC parameters use the same names as the CLI flags with underscores in place of hyphens. Positional IDs use the corresponding ID field and positional text uses `text`.

### Task examples

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `example-add 3 <text>` | `example.add` | Append a layout or other example to task 3 and return its ID |
| `example-edit <id> <text>` | `example.edit` | Replace one example in place |
| `example-delete <id>` | `example.delete` | Remove one example and clear the section when empty |
| `example-list 3` | `example.list` | List task 3's examples in insertion order |

Pass the entire layout as one argument. This shell example uses two widths and replaces only the narrow layout.

```sh
wip example-add 3 '  ┌────────────────────┐
  │ > Alpha  Beta      │
  │ Enter Save  q Quit │
  └────────────────────┘' --session-id "$session_id"
narrow=$(wip example-add 3 '  ┌───────────┐
  │ > Alpha   │
  │ Enter Save│
  │ q    Quit │
  └───────────┘' --session-id "$session_id")
wip example-edit "$narrow" '  ┌───────────┐
  │ > Beta    │
  │ Enter Save│
  │ q    Quit │
  └───────────┘' --session-id "$session_id"
wip example-list 3 --session-id "$session_id" --json
wip plan-preview --session-id "$session_id" > draft.html
```

The `examples` array contains `id` and `text`. IDs belong to the session and survive edits and task moves. Deleted or discarded IDs stay reserved. The list shows the latest proposal. `task-show` shows the active examples as one string joined by blank lines, or null when empty. Approve an example edit like any other plan change. Examples create no checks or criteria. A change to examples alone leaves completed tasks closed.

Use nonblank UTF-8 text up to 1 MiB per example. The editor preserves spaces and line breaks and normalizes CRLF to LF. Preview and dashboard use monospaced text with horizontal scrolling. Headings, checkboxes, markup and URLs inside examples stay literal.

A free-form `### Examples` section imports as one entry. Edited examples export under a single heading, each in a tilde fence tagged `wip-example`. The exporter chooses a fence longer than any run of tildes in the text, with at least three tildes. When editing the file, keep each opening and closing fence on its own line. Import preserves the IDs of unchanged examples on the same task.

### Required checks

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `check-add <name> [--task-id 3]` | `check.add` | Append a required check |
| `check-edit <name> --new-name <new-name> [--task-id 3]` | `check.edit` | Rename a check in place |
| `check-delete <name> [--task-id 3]` | `check.delete` | Remove a check |
| `check-list [--task-id 3]` | `check.list` | List the required checks for one scope |

Use `--session-id` on each command. By default the commands use the session's `## Checks` list. With `--task-id 3` they use task 3's `### Checks` list alone. The same name can appear in both scopes. Names are case-sensitive. Leading and trailing whitespace is ignored and internal whitespace collapses to a single space. Renaming or deleting a repeated imported name applies to every occurrence. Deleting the last check removes its section.

For a plan with task 3 at revision 1, add a final suite and a focused check before approval.

```sh
wip check-add 'go test ./...' --session-id "$session_id"
wip check-add 'go test ./reader' --task-id 3 --session-id "$session_id"
wip check-list --task-id 3 --session-id "$session_id" --json
wip plan-preview --session-id "$session_id" > review.html
wip plan-approve --revision 3 --session-id "$session_id"
```

Each change prints the pending revision. The list shows the latest proposal, including a rejected draft. JSON contains `session_id`, `project_id`, `revision`, `approval`, `scope` (`session` or `task`), `task_id` for a task and `checks` in first appearance order. The list is empty when there are no checks in that scope. Draft results include `active_revision`. The active checks and reports remain visible through `task-show` until approval.

Before reporting, match the `check-list --json` revision and approval to the approved plan. Verify `scope` and, for task checks, the selected `task_id`. A pending or rejected draft can rename a check while the approved name still applies. In that case use `plan-show --json` for the active `session_checks` and `task-show <id> --json` for the active task’s `checks`. For example, if the draft renames `Build` to `Compile`, report `Build` until the new revision is approved.

The names are inert text. Defining a check creates no result. Use `task-check` for a task and `session-verify` for the suite. See [report input](#report-input) and [reopening tasks](#reopening-tasks).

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
| `task-reopen 3 --reason <text>` | `task.reopen` | Reopen a closed task and start a fresh attempt |
| `task-handoff 3 <report>` | `task.handoff` | Record progress, decisions, remaining work and uncertainties for the next worker |

Use `wip task-start 3 --session-id "$session_id" --actor worker` to claim an open task in the approved current revision. The actor defaults to `agent`. Only one worker can hold the claim at a time. The command prints the new implementation step ID and supports the same JSON fields as `step-start`.

Use `--if-version N` with `task-start`, `task-block`, `task-unblock`, `task-handoff`, `task-check`, `task-done` or `task-reopen` to require the version displayed by `task-show`. The server compares the latest event ID for this task or a plan import, edit or decision in this session. Progress on another task and reads leave the version stable. An approved revision updates every task version. A pending draft leaves active task versions intact. On conflict, reload the task with the suggested command before deciding whether to retry.

A manual block holds open or active work. A block or an unmet prerequisite prevents starting or completing the task. Unblocking clears the manual reason and preserves any prerequisites and live claim. Use `--actor` to attribute either operation, defaulting to `agent`. The reason follows the same text rules as plan rejection. A pause prevents claims and completion. During a pause or pending approval, workers can still block, unblock and hand off current open tasks.

A handoff preserves approval, claims, steps and blocks. The reporter identifies themselves in the report. The holder finishes the step explicitly. The next worker reads the latest report with `task-show` and claims the task with `task-start`. Block, unblock, handoff and completion return `project_id`, `session_id`, `task_id`, `revision` and the resulting `version` with `--json`.

Use `step-finish` with any valid outcome to release the claim. The task stays open. A retry creates a new step and checks approval again. A new decision, a restart or an import retaining the task preserves the claim. An ordinary named step can start without approval and has its own lifetime, even if named `implementation`.

Use `wip task-done 3 --session-id "$session_id" --actor Ben` to complete an eligible task in the approved current revision. The session must be open and unpaused. Ben can close an unclaimed task or finish Ada's claim. In the latter case the server finishes her implementation step as `succeeded` and records both events under Ben's name. Other steps remain open. The actor defaults to `agent`.

Each criterion and each distinct local check needs its own latest passing report. The first pending item in plan order appears in the error with its state and the command to report it again. After supplying the missing report, refresh the version before using `--if-version`. A successful command prints `Task #3 completed · version N`, where N is the completion event ID.

For an open task, the last verified checkpoint in the current revision fixes the source for completion. Set `source_revision` to its `base_commit` and `source_digest` to its `verified_digest` on each required report. Without a verified checkpoint, the latest report for each item in this attempt suffices. A task without required checks or criteria needs no reports.

When moving from snapshot A to a new snapshot B, use this order for each task.

1. Run the focused checks for B and report the named checks and criteria with B's pair. Until you save the checkpoint, `task-show` and the dashboard still show results for A.
2. Save the verified checkpoint for B with `checkpoint-set`. Use the latest `if_event_id` from `checkpoint-show --json`. Reports for B submitted since the last verified checkpoint for A now apply.
3. Check `task-show` and run `task-done`. Later source changes preserve closed tasks and their completion evidence. Reopening requires a fresh attempt.

Repeating a checkpoint for B preserves its reports. Returning to A requires saving the checkpoint for A first, then submitting fresh reports. This keeps late results from A's earlier run in history. A pass or failure missing either identifier cannot replace a matching result. Before the first verified checkpoint, an invalidation applies to the latest report for that item. Once A is verified, an invalidation without a digest applies to A. To invalidate a pending report for B, include its digest. The invalidation follows that report when B becomes current.

### Reopening tasks

Use `task-show` to read the current version. For example, if task 3 is closed at version 12, reopen it with a reason and the expected version.

```sh
wip task-reopen 3 --session-id "$session_id" --reason "Repeat the resize check" \
  --actor Ada --if-version 12
```

The server records `task-reopened` with the actor, reason and task ID. The actor defaults to `agent`. The server rejects a stale version, an already open task or a paused or finished session. When an early reviewer requests changes, resolve the findings and obtain approval of the corrected task before reopening. Reopening retains plan approval and earlier history. Dependent work must wait for the prerequisite to close again. Submit fresh task reports before `task-done` and repeat the required session checks and final review.

Approving a draft reopens closed tasks whose effective requirements, criteria or named checks changed. Shared rules affect all tasks. Local rules affect only their task. Order changes and equivalent check lists preserve progress. The server records each automatic reopen with the approval. Before the first approval, edits and imports apply directly to the initial plan.

### Steps and notes

| CLI command | JSON-RPC method | Result |
| --- | --- | --- |
| `step-start <name> [--task-id 3]` | `step.start` | Open a named step at session or task scope and return its `step_id` |
| `step-start <name> --review-task <id> --actor <tdd\|review>` | `step.start` | Time the selected review round or correction |
| `step-start <name> --testing-task <id> --actor tdd` | `step.start` | Start or retry the selected repeat testing task |
| `step-start <name> --delivery-task <id> --actor <name>` | `step.start` | Time the selected delivery attempt |
| `step-finish <step_id> --outcome <value>` | `step.finish` | Record the finish time and outcome of that open step |
| `comment-add <text> [--task-id 3] [--actor Ada]` | `comment.add` | Append a comment to the session or task timeline |
| `decision-add <text> [--task-id 3] [--actor Ada] [--reason <text>]` | `decision.add` | Record a decision and optional rationale in history |

A new session accepts named steps immediately. Each start creates a fresh ID, even when another step has the same name. The CLI preserves surrounding spaces and treats names as inert text. Use `--` before a name starting with a dash. IDs are positive decimal integers up to 9223372036854775807.

Choose the form for the current stage. Use the actual IDs from the recommendation and confirm the returned step ID in the corresponding `session-context` view.

| Stage | Start | Confirm |
| --- | --- | --- |
| Repeat testing after final corrections | `wip step-start "Final testing #2" --testing-task "$testing_id" --actor tdd --session-id "$session_id"` | `--view verify` and `testing_task.testing.attempt.step_id` |
| Early batch verification | `wip step-start "Check focus" --session-id "$session_id"` | `--view verify` and the matching `step_id` in `view.verify.named_steps.open` |
| Selected full review round | `wip step-start "Full review #2" --review-task "$round_id" --actor review --session-id "$session_id"` | `--view review` and `view.review.round.attempt.step_id` |
| Selected transfer after clean review | `wip step-start "Apply changes" --delivery-task "$apply_id" --actor lead --session-id "$session_id"` | `--view delivery` and `view.delivery.apply.attempt.step_id` |

Omit `--actor` for ordinary steps. Add `--task-id` only to scope one to an open task. The first planned testing task uses a claim through `task-start`. A review marker requires `--actor review` for a round or `--actor tdd` for a correction. For a correction match the selected finding's `marker.attempt.step_id`. Delivery requires the responsible actor and the selected reserved ID. Use `view.delivery.testing.attempt.step_id` for destination testing.

```sh
step_id=$(wip step-start "Check links" --session-id "$session_id")
wip step-finish "$step_id" --outcome failed --session-id "$session_id"
retry_id=$(wip step-start "Check links" --session-id "$session_id")
wip step-finish "$retry_id" --outcome succeeded --session-id "$session_id"
```

Start prints the step ID. Finish prints the ID and outcome. Use `succeeded`, `failed`, `cancelled` or `interrupted`. Reporting a failed attempt is a successful command. The server timestamps both transitions and marks an interruption time as observed. Open steps survive restarts. Finish each step once in its original session.

Use `wip step-start "Review" --session-id "$session_id" --task-id 3 --json` only when task 3 already exists and is open in that session. Import a plan to create tasks. Starting or finishing an ordinary step leaves the task unchanged. Both JSON results include `session_id`, `project_id`, `step_id` and nullable `task_id`. Start adds `started_at`. Finish adds `finished_at`, `outcome` and `finish_observed`. Comments and decisions preserve the current approval.

Use `comment-add` and `decision-add` to append notes to an open session. Omit `--task-id` for a session note. The actor defaults to `agent`. Both commands print the event ID. With `--json`, they return `session_id`, `project_id`, `event_id`, `recorded_at` and the task ID when supplied. A task note advances the task version to its event ID.

```sh
wip comment-add "Resize cases need a second pass" --session-id "$session_id"
wip decision-add "Keep the second link" --task-id 3 --actor Ada --reason "The URL alone is ambiguous" --session-id "$session_id"
wip session-history 3 --session-id "$session_id"
```

The session timeline includes both notes. Task history shows only the decision. To correct a decision, append another entry. History and the dashboard preserve the earlier choice and show the full text and optional reason separately. Links and commands remain inert text.

### Report input

For `<report>`, pass one JSON object as a quoted argument or use `-` to read it from stdin. Send the object as `params.report`. The `--json` flag controls output only.

| Command | Required fields |
| --- | --- |
| `task-check`, `session-verify` | `reporter`, `revision`, `name`, `outcome` (passed, failed or invalidated), `started_at`, `finished_at` |
| `task-handoff` | `reporter` and arrays of strings for `done`, `remaining`, `decisions`, `uncertainties` |
| `session-review` | `reporter`, `revision`, `decision` (approved or changes_requested), a `findings` array of strings and the [known source identifiers](#source-for-final-checks-and-review) |
| `checkpoint-set` | `reporter`, `revision`, `if_event_id`, `base_commit`, `initial_snapshot`, `check_refs`, `environment` and the [next action or blocker](#session-checkpoints) |
| `checkpoint-patch` | `reporter`, `revision`, `if_event_id` and [fields to update](#partial-checkpoint-updates) |
| `check-batch` | `key`, `revision`, `source_revision`, `source_digest` and ordered [reports](#batch-check-reports). For repeat testing use the active `testing_step_id` |
| `task-review` | `reporter`, `revision`, `source_revision`, `source_digest` and either `risk` or the [reply fields](#early-reviews-and-corrections) |
| `correction-add` | `reporter`, `revision`, `review_id` and the ordered `corrections` array |
| `correction-check` | Check report with both source identifiers, `review_id` and `finding` |

For a check, use a valid actor name for `reporter`, the positive integer revision of the current plan and a nonblank `name`. Supply both times in RFC 3339 with a zone and up to six fractional digits. The server stores UTC. Equal times are valid. The finish must be at or after the start. Optional strings include `source_revision`, `source_digest`, `command` and `notes`. The optional `evidence` array preserves the supplied strings and order. Notes and references can contain tabs and LF or CRLF line breaks. Use each key once. Unknown fields, nulls, unsafe controls and trailing documents are errors.

`task-check` requires a current open task. It accepts a report during a block or claim and advances the task version. Ordinary `session-verify` accepts reports before tasks close. Both work during a pause and on pending or rejected plans. Both require an unfinished session. For a registered round follow [repeat final testing](#repeat-final-testing) and supply its `testing_step_id` on each attempt report.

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

### Batch check reports

Use `check-batch -` (`check.batch`) for one related set of checks on the latest verified checkpoint of an approved revision. Match both source identifiers against the current source. If a correction changed the source, save its verified checkpoint first. Submit the document as `params.report`. Keep the batch within 1 MiB of UTF-8 JSON, including stdin whitespace, and include 1 to 64 reports.

For [repeat final testing](#repeat-final-testing), set the positive `testing_step_id` once at the top level and use `reporter` set to `tdd` in every item. The ID applies to the whole session batch. A task batch or an individual item cannot carry it. The server checks ownership, source and holds before writing any result. After a lost reply replay the original document, including its step ID. A retry uses a new step and key. For an invalidation after closure omit the step ID.

```sh
wip check-batch - --session-id "$session_id" --json <<'REPORT'
{"key":"suite-A-1","revision":1,"source_revision":"base","source_digest":"A","reports":[
  {"reporter":"Ada","name":"Build","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z","outcome":"passed"},
  {"reporter":"Lin","name":"Race","started_at":"2026-12-27T09:00:09Z","finished_at":"2026-12-27T09:01:00Z","outcome":"failed","evidence":["/missing/race.log"]},
  {"reporter":"Ada","name":"Docs","started_at":"2026-12-27T09:01:00Z","finished_at":"2026-12-27T09:01:01Z","outcome":"passed"}
]}
REPORT
```

This example uses session scope. For one open ordinary task, add `--task-id 3 --if-version "$version"` together. Send both selectors alongside `report` in RPC parameters. Read the version from the selected task. Each item must use an exact published check name, or a descriptive name with a valid task `criterion_id`. Distinct check names and criterion IDs each occur at most once. Keep the revision and source only at the top level. Use the same times, outcomes and optional evidence, notes and command as for a single report. Keep delivery, corrections and unrelated retries separate.

The server checks the version once and accepts all items or none. It reports an invalid item by its one-based position. A valid failure is evidence. Here three events are saved, and Race remains outstanding. Each pass or failure gets a timed step. An invalidation requires a current result and gets no step. The JSON result is at most 16 KiB. It identifies the session, project and revision, with ordered `items` containing `position`, `outcome`, `event_id` and the applicable `step_id`. Task batches also return `task_id` and the final `version`.

Generate a new nonblank `key` per submission within the session. Retain the document, scope and original version until you confirm the response. After a lost reply, explicitly replay the same submission with its original key and selectors. An identical replay returns the original references, even after restart or completion. Reusing the key with different content or scope returns a conflict. For a fresh Race pass use a new key and the current task version if applicable. Confirm outstanding checks with `session-context --view verify` before closing work.

Use single reports before a verified checkpoint, or for unrelated checks and attempts. For a confirmed older client without the command or a service returning **Method not found**, use the existing single operations. Inspect command help when support is unknown. Surface authentication, transport, validation and malformed-response errors. Never switch write paths automatically after an uncertain response.

### Early reviews and corrections

Plan an early review when one decision could invalidate later work. Record the risk and the work it holds. For example, a plan producer can drop a required edge while still producing valid Markdown. Put `Early review #1` after the producer and make the consumer depend on that review. For a low-risk change explain why review can wait and proceed to final testing after implementation. See the [isolated comparison](tasks/WIP-78-early-review.md).

After focused checks, self-review and a verified checkpoint, close the target. For a planned round the coordinator starts the ordinary review task as `review` before requesting `task-review` on the closed target. Send a fresh independent reviewer the approved behavior, risk, public reproduction, source, check events, held work, round, step and request IDs. Read `session-context --view review --task-id 2 --json` with the session ID when the ordinary review is task 2. Compare its claim to the handoff and inspect the target and request separately in `view.review`. On recovery use the same live attempt only for its original owner. Resolve missing evidence through [worker handoff](#worker-handoff).

The plan must be approved and the session unpaused. Include the risk to examine. The request returns an event ID and takes priority over ordinary implementation in `session-next`. Use `task-show` to see the request. When a source is already recorded, use its revision and digest. Even a checkpoint without a verified digest fixes the base commit for the next request. After a source change, record the new checkpoint and submit a fresh request, even if you returned to an earlier digest. A new risk or source can replace a pending request.

While the review is pending, `task-start` and `task-done` reject every later task in the current plan order, even without a dependency. A worker who already holds a claim keeps it. The error identifies the review event and task. After changes are requested, the restriction continues through the last passing correction check until the reviewer approves the fresh request for the corrected source.

```sh
wip task-review 3 --session-id "$session_id" --json \
  '{"reporter":"Ada","revision":1,"source_revision":"base","source_digest":"A","risk":"Check selection after resize"}'
```

The reviewer supplies the request's `event_id` as `request_id`. Use the same task, revision and source. Replace the example IDs below with the actual event IDs. A stale reply leaves workflow history unchanged. Use `approved` with `findings: []` to proceed, or `changes_requested` with one or more findings.

```sh
wip task-review 3 --session-id "$session_id" --json \
  '{"reporter":"Lin","revision":1,"source_revision":"base","source_digest":"A","request_id":7,"decision":"changes_requested","findings":["Resize loses the selected link"]}'
```

For findings from either review command, use the **decision** event ID as `review_id`. Number findings from 1 in the review's order. Give each finding one location, trigger and expected focused check. The batch order determines which correction comes next. A repeated batch, missing finding or unrelated review is rejected. Corrections preserve plan approval. Changes to agreed requirements or criteria require a new preview and approval.

```sh
wip correction-add --session-id "$session_id" \
  '{"reporter":"Lead","revision":1,"review_id":8,"corrections":[{"finding":1,"location":"reader/links.go","trigger":"Resize with duplicate links","check":"go test ./reader -run TestResize"}]}'
wip correction-check --session-id "$session_id" \
  '{"reporter":"Ada","revision":1,"review_id":8,"finding":1,"name":"go test ./reader -run TestResize","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z","source_revision":"base","source_digest":"B"}'
```

Report each focused check with the expected name, source and times. A failure stays pending. A pass advances the batch. The dashboard and task details show the current work. History retains the original findings, all attempts and later decisions.

For a clear early finding, keep the ordinary claim while the linked fixes run. If scope is ambiguous, pause dependent work and obtain approval of a revised draft. After the last early fix, a fresh tester runs the complete suite in a named step and saves its result and source in the checkpoint. Submit the same risk on the corrected source when `session-next` asks for a fresh request. Add a timed repeat round and send its new request ID to a fresh reviewer. Close the ordinary claim after approval. Keep separate numbering for early and full rounds.

The planned final testing task still runs fresh checks after implementation, even on the same source. When resuming an interrupted phase, retain applicable passes with matching source, scope and inputs, including when a replacement starts a new step. Only clean final approval on that source can authorize delivery.

After final corrections, submit fresh reports for every required session check on the corrected source and repeat `session-review` before closing the session.

For both review types, use the source from the last successful correction check until the next decision. If the files change again, save a verified checkpoint and run the required checks on that snapshot. Saving a checkpoint for the same source keeps this rule in effect. Late suite reports for a different source remain in history and cannot authorize approval.

### Review tasks

Use `task-add --review-task` to show a round or correction in progress while keeping the approved plan, its preview and export, and any pending draft intact. New requirements and acceptance criteria still need a revised plan and approval. Omit `--requires`. Review tasks follow the existing review and correction order.

For an early round, first submit the `task-review` request for the completed task. Add the round when `session-next` shows `task-review` with actor `reviewer`. For a final round, add it when `session-next` shows `review`. Give each round a distinct summary.

```sh
wip task-add --session-id "$session_id" --review-task --summary "Review #1" \
  --details "Check selection after resize"
```

To time a round, start it when the reviewer begins work. Use the ID from `session-next --json` and the exact summary from `task-list`. For example, if the selected round is 11, run

```sh
wip step-start "Full review #2" --review-task 11 --actor review --session-id "$session_id"
```

Submit the independent reviewer’s decision with the usual `task-review` or `session-review`. Both decisions close the round. For a revision using review tasks, include both source identifiers on every required session check and decision. A pass with either identifier missing or blank stays in history. Run and report the check with the complete pair before review. Use an empty findings array for approval. If an earlier final approval omitted the source or included findings, the first marked round supersedes that approval. Submit a fresh final review before closing the session. A clean round needs no fixes. Reopening the original task before its first reply closes the pending early round as superseded.

For `changes_requested`, submit one `correction-add` batch as above. Then add the fixes in batch order. Supply the decision event ID and each original finding number. For example, a batch can address finding 2 before finding 1.

```sh
wip task-add --session-id "$session_id" --review-task --summary "Restore focus after resize" \
  --review-id "$decision_id" --finding 2
wip task-add --session-id "$session_id" --review-task --summary "Handle an empty list" \
  --review-id "$decision_id" --finding 1
wip task-list --session-id "$session_id"
```

Start a correction with the same selector and actor `tdd`. For example, if the first pending finding has marker 8, run

```sh
wip step-start "Restore focus after resize" --review-task 8 --actor tdd --session-id "$session_id"
```

Use `correction-check` once per attempt. A failed check leaves its fix open. A passing check closes the fix without an implementation claim, `task-check` or `task-done`. For the next round, make the fresh early request or repeat final checks on the corrected source, then add `Review #2`. Later slices remain blocked until early approval. After the last early or final correction passes, repeat all required session checks and obtain fresh final approval, even when the source pair has not changed.

`task-list`, `task-show`, the dashboard and `session-export` mark these entries with `[review]` or JSON `review_task: true`. `review_target` identifies the original task for an early review. `review_id` identifies the decision, and `finding` identifies its correction. `session-next` returns the relevant `review_task_id` alongside the ordinary action and target. After an interrupted write, consult `task-list` before retrying. Duplicate rounds and fixes return the existing task ID in the diagnostic and leave progress unchanged.

Timing is optional. A start moves the selected marker from **Open** to **Active** and returns a step ID. Use only one selector. The server rejects a duplicate start, an out-of-order marker and a start during a pause, blocker or pending draft. `task-show --json` and `session-next --json` show the active `review_attempt` with its `actor`, `step_id` and `started_at`. The marker has no claim. If a worker stops, use `step-finish <step_id> --outcome interrupted` with the session ID. An interruption, cancellation, failure or failed correction check keeps the work so far and returns the marker to **Open**. Use a fresh step for a retry. The actual decision or passing correction check closes its marker. A manual success is rejected. After a restart, inspect the existing attempt before retrying.

`task-list` shows review, repeat testing and delivery time. `task-show` and `session-export` also show ordinary task time. `session-status`, `session-context` and `session-export` show the session total. JSON uses `work.elapsed_us` for completed intervals and an optional UTC `work.running_since` for live work. Add the time since this anchor to obtain the current duration. A measured zero has `elapsed_us: 0`. Missing work records leave the field absent. Older corrections count their reported check times. Untimed review decisions alone supply no duration.

### Repeat final testing

The first final testing task belongs to the plan. After a full review requests changes, finish all linked corrections and save the corrected checkpoint. Match the approval, decision, source, findings and required checks in the review and verify views. With pending checks and a known source, `session-next` recommends `verify` and gives the decision ID for registration. With no required checks proceed directly to review. Early batches use an ordinary named step.

The coordinator registers the round once. Use the decision event ID and omit other task options. The server reserves a stable ID on the approved revision and derives the summary, starting with `Final testing #2`. Numbering continues across revisions in the same session. Only registered rounds count. The round follows the fixes without changing the approved Markdown or creating a claim. Duplicate registration and competing starts fail. Check the returned `task_id`, `summary`, `revision` and `testing` object with its `round`, `review_id`, `source_revision` and `source_digest`. Hand the verified pair, decision, task and checks to the tester.

```sh
wip session-context --session-id "$session_id" --view review --json
wip session-context --session-id "$session_id" --view verify --json
wip task-add --session-id "$session_id" --testing-task --review-id "$decision_id" --json
wip session-next --session-id "$session_id" --json
```

The tester matches `step-start` and the open `testing_task` before using its exact ID and summary. After starting, compare the returned ID against `testing_task.testing.attempt.step_id` and `task.testing.attempt.step_id` in the verify view. Confirm actor `tdd`, the current source, active status and an empty claim. The ordinary named-step lists exclude these attempts.

```sh
step_id=$(wip step-start "Final testing #2" --testing-task "$testing_id" --actor tdd --session-id "$session_id")
wip session-context --session-id "$session_id" --view verify --json
```

For example, on revision 1 with base `base`, digest `B` and testing step 18, report the actual check times and result. The acknowledgement's `step_id` is the check's own step. The report's `testing_step_id` links the check to the attempt. A stale step, unrelated selector, wrong revision or mismatched source cannot supply evidence. Earlier unlinked reports stay in history.

```sh
wip session-verify --session-id "$session_id" - <<'REPORT'
{"reporter":"tdd","revision":1,"name":"Build","outcome":"passed","started_at":"2026-01-01T10:00:00Z","finished_at":"2026-01-01T10:00:01Z","source_revision":"base","source_digest":"B","testing_step_id":18}
REPORT
wip session-context --session-id "$session_id" --view verify --json
wip step-finish "$step_id" --outcome succeeded --session-id "$session_id"
wip session-next --session-id "$session_id" --json
```

With a verified checkpoint you may submit the checks together. Each acknowledgement still identifies its own check event and step.

```sh
wip check-batch - --session-id "$session_id" --json <<'REPORT'
{"key":"round-2-step-18","revision":1,"source_revision":"base","source_digest":"B","testing_step_id":18,"reports":[
  {"reporter":"tdd","name":"Build","outcome":"passed","started_at":"2026-01-01T10:00:00Z","finished_at":"2026-01-01T10:00:01Z"},
  {"reporter":"tdd","name":"Browser","outcome":"failed","started_at":"2026-01-01T10:00:02Z","finished_at":"2026-01-01T10:00:05Z"}
]}
REPORT
```

Here Browser remains pending. Finish this attempt as failed and use a new key and step for its retry.

Use success only when every required check passes and the recommendation is `step-finish` for the same attempt. The server checks the evidence again before closing the round. The next action is `review`. For failure, cancellation or interruption finish with `failed`, `cancelled` or `interrupted`. Retry on the same task with a fresh step. Keep applicable passes from that round. Rerun missing, failed and invalidated checks. An invalidation after closure and before the next review uses the same source pair without a step ID and reopens the round. A pause, draft or checkpoint blocker suspends starts and success. Release the hold to resume the same attempt.

After a restart or lost reply, match the task and attempt in the verify view, `task-show` and `session-history`. Require independent ownership evidence. If a worker stopped, confirm the exact step before releasing it as interrupted. A replacement starts a fresh attempt. A changed source, reopened plan task or replacement revision supersedes obsolete testing and interrupts any live attempt. Even a return to the original digest requires fresh evidence. When the correction batch still applies, register another round with its original decision ID. After reopening planned work, resume ordinary verification until another full review requests corrections.

Task views label the round `[testing]` and expose `testing.attempt`. The export includes `testing_attempts` in step order. Activity and history record `testing-task-added`, the step events and any `testing-task-superseded`. Work includes attempts once, excluding idle gaps and holds. The first planned testing task, ordinary named steps and destination testing retain their own selectors.

Check `workflow.truncated` in status and `truncated` in context. For abbreviated testing fields, read `task-show <id> --json` with the session ID and compare the full source pair before acting. If an invalidation interrupts an active review, complete the testing retry first. Resume the same review marker with a fresh step. An early review request suspends successful testing completion until approval on the same source. The testing clock and linked checks exclude this wait. Unrelated work still contributes to session time.

While repeat testing is recommended or held, `session-context --view review --task-id <id>` keeps the selected task detail alongside the testing task and its attempt. The review view follows the final decision that requested corrections, including their repair order. A pending early review takes priority when the recommendation is `task-review`.

During a pause, checkpoint blocker or draft question, the recommendation describes the hold and still exposes `testing_task`. An active attempt retains its step ID with a stopped clock. In `session-context` an explicit `--task-id` changes the detail selection while preserving the recommendation.

The attempt bounds the time of its linked reports. A report that starts before a retry cannot add work during the preceding idle gap. History keeps the submitted times. Status may shorten both source fields to fit escaped text in the workflow budget.

For older installations check both `task-add --help` and `step-start --help` for `--testing-task`. Confirm the running service's capabilities independently and verify in the session and history that no round was registered. An invalid parameter or a lost reply alone does not establish missing support. Only on a confirmed older installation use `step-start "Final testing #2"` without a selector and recover it from `view.verify.named_steps`. Report the same required checks without `testing_step_id`, finish the named step and record the fallback in the checkpoint. Resolve ambiguity before a retry.

## Decisions and evidence

The server uses the same decision for `session-next` and the stage in `session-status`. Each query reads the active plan and any outstanding draft. Paused and finished sessions remain readable.

Evaluate `session-next` using only stored records. Return the same decision until those records change. Use this order.

1. Report a finished session or recommend `session-resume` for a paused one. For a pending question round, including a draft, recommend `answer` for the owner or `revise` for the agent after submission. Without an approved plan, request a missing plan, corrections to a rejected plan or approval of a pending question-free revision.
2. In an approved plan, report any [checkpoint blocker](#session-checkpoints) and how to clear it before recommending work.
3. Handle requested task reviews and their corrections first. Then skip closed and blocked tasks. Continue an eligible live claim with its holder, resume a task with a handoff or start an open task, in that order. Break ties in saved order. A named step alone has no effect on selection. A handoff does not create a block. When no task is eligible, report the blockers and direct the agent to task details.
4. When all plan tasks are closed, resolve outstanding findings. For a registered round recommend `step-start`, `verify` or `step-finish` according to its attempt and checks. Otherwise request missing session checks for the current source, then the required final review.
5. Once the review is approved, request a decision on any outstanding draft with `draft-decision`. Complete [worktree delivery](#worktree-delivery) when requested. Recommend closing any remaining open steps, then recommend `session-finish`. Preserve the final reports with the completed session.

Bind approval to the plan's requirements, task definitions and acceptance criteria. Changing those requires a new approval. Updating progress leaves the approval intact.

Once all tasks in an approved plan are closed and all corrections have passed, the server recommends `verify` while any required session check remains pending. It recommends `review` once they all pass and any registered repeat testing has closed, or when the plan has no required session checks. Submit a review only on an unpaused session after plan approval, task completion and passing required session checks. Only a final approval for the current source and attempt allows closure. A request for changes requires at least one nonblank finding and leads to `correct`. Submit another review after corrections. Invalidating a required check requires a fresh pass. After approval, complete any requested delivery and finish open steps before running `session-finish`. The server rechecks these conditions and records the finish time once.

For `verify`, the reason names the first pending check by its position in the plan and its state on the current source. For example, `Run the final session checks. Check #2 "Firefox dashboard" (missing).` means a report for `Firefox` alone cannot satisfy that check. Long names are abbreviated. Read the [approved check names](#required-checks) for the full name.

Agents run checks outside `wip`. The `task-check` and `session-verify` commands accept reports. Store the check name, outcome, reporter, relevant task or session, plan revision and step times. Preserve any supplied source revision, digest or evidence reference as metadata. Commands and references in a report are inert text.

- Each nonblank top-level item in a shared or local Checks list names one required session or task check. Drop the list marker, trim and fold whitespace on both sides and preserve case and inline Markdown. Repeated names count once. Extra reports remain visible.
- Use the last applicable event for each check or criterion in its session, revision and scope. Task checks apply only to their own task and [source at completion](#task-progress). A missing, failed or explicitly invalidated report leaves that check pending. A newly approved revision starts without applicable results.
- Keep all previous reports in history, including reports that an agent has superseded.

Only an agent can report an external source change. An edit outside `wip` alone never changes a session's status.

### Session checkpoints

Use `checkpoint-set <report>` (`checkpoint.set`) to save recovery details for the current plan revision. Use `checkpoint-show` (`checkpoint.show`) to read them after an interruption. Both require `--session-id`. The latest event ID appears in `session-status` and the dashboard. Earlier reports remain in `session-history`. A verified checkpoint selects which [task checks](#task-progress) and [final checks and reviews](#source-for-final-checks-and-review) apply.

Limit each submitted checkpoint report to 1 MiB. For the first checkpoint use `if_event_id` zero. Include the reporter, current revision, fixed base commit, initial snapshot, check references, explicit environment overrides and a next action or blocker. Before the first passing check, omit both verified fields. Use empty arrays or objects for absent references or overrides.

```sh
wip checkpoint-set --session-id "$session_id" - <<'REPORT'
{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","task_id":1,"task_snapshot":"/missing/start","check_refs":[],"environment":{},"next_action":"Run tests"}
REPORT
wip checkpoint-show --session-id "$session_id" --json
```

Each `checkpoint-set` update replaces the full report. Copy the last checkpoint event ID into `if_event_id`. If another worker saves first, read the new checkpoint and reconcile the reports before retrying. Keep the same base commit. For an unfinished task, include both its ID in the current plan and the snapshot from before editing that task. The verified pair identifies the last passing source. In this example the first checkpoint was event 4 and task 2 is unfinished.

```sh
wip checkpoint-set --session-id "$session_id" - <<'REPORT'
{"reporter":"Ada","revision":1,"if_event_id":4,"base_commit":"base","initial_snapshot":"/missing/start","verified_snapshot":"/missing/passing","verified_digest":"digest-A","task_id":2,"task_snapshot":"https://example.invalid/before","check_refs":["go test ./..."],"environment":{"TMPDIR":"/var/tmp"},"blocker":"Interrupted"}
REPORT
wip checkpoint-show --session-id "$session_id"
```

Use a checkpoint `blocker` when the entire session must wait, even if the report names one unfinished task. For approved, unpaused work, `session-next`, `session-status` and the dashboard show the reason and the recovery command. The session stage is `blocked` even after all tasks close. The blocked count still counts individual tasks held by manual blocks or dependencies. Workers can inspect the session, report checks and hand off work. The server rejects `task-start`, `task-done` and `session-finish` while the blocker applies.

To resume after the interruption above, read the current checkpoint and replace it with a full report containing `next_action` and omitting `blocker`. Here the blocked checkpoint was event 9. Use the actual ID from the query.

```sh
wip checkpoint-show --session-id "$session_id" --json
wip checkpoint-set --session-id "$session_id" - <<'REPORT'
{"reporter":"Ada","revision":1,"if_event_id":9,"base_commit":"base","initial_snapshot":"/missing/start","verified_snapshot":"/missing/passing","verified_digest":"digest-A","task_id":2,"task_snapshot":"https://example.invalid/before","check_refs":["go test ./..."],"environment":{"TMPDIR":"/var/tmp"},"next_action":"Continue task 2"}
REPORT
wip session-next --session-id "$session_id"
```

Only the latest checkpoint of the current revision can hold work. A stale update leaves it in place. Clearing it preserves claims, dependencies and pending reviews. Use `task-block` and `task-unblock` for one task. Use `session-pause` and `session-resume` to suspend and restore session activity, including step starts and reviews. Resuming a paused session restores any outstanding checkpoint blocker.

Snapshot references and check references are inert text. The server stores only supplied values. Reports accept up to 1 MiB of JSON. Supply only non-sensitive overrides using `TMPDIR`, `GOTMPDIR`, `GOCACHE`, `GOMODCACHE`, `CGO_ENABLED`, `GOOS`, `GOARCH`, `GOTOOLCHAIN`, `GOPATH`, `GOROOT`, `GOMAXPROCS`, `LANG`, `LC_ALL`, `TZ`, `TERM`, `COLORTERM`, `COLUMNS` or `LINES`.

#### Partial checkpoint updates

When you already hold the current event ID, use `checkpoint-patch -` (`checkpoint.patch`) to update only the fields you need. This example continues the blocked checkpoint above.

```sh
wip checkpoint-patch - --session-id "$session_id" --json <<'REPORT'
{"reporter":"Lin","revision":1,"if_event_id":9,"blocker":null,"next_action":"Continue task 2","append_check_refs":["go test ./...","log-B","log-B"]}
REPORT
```

Send the patch as `params.report`. It must fit 1 MiB of UTF-8 JSON including stdin whitespace. The complete compact checkpoint must also fit 1 MiB after JSON escaping. Supply the reporter, current approved revision, positive event ID and at least one change. The latest checkpoint must belong to that revision. Omitted values survive. Only `checkpoint-set` can create a checkpoint or replace the entire report.

- Keep `base_commit` and `initial_snapshot` out of the patch. Replace `verified_snapshot` and `verified_digest` together with nonblank values. If a correction superseded the old pair, supply the current pair explicitly before editing metadata.
- Supply `task_id` and `task_snapshot` together, or set both to null to clear the unfinished task.
- Keep exactly one nonblank `next_action` or `blocker`. To switch, explicitly clear the old field with null.
- Replace `environment` as a whole. Use an empty object to clear it. Append references in order with `append_check_refs`. Keep existing entries and skip exact repeats among old and new values. The example appends only `log-B`.

The confirmation includes `session_id`, `project_id`, `revision` and the new `event_id`. Use that ID on the next patch. An action-only edit needs no extra read. On conflict, read `checkpoint-show --json`, reconcile the latest report with your intended change and use its event ID. On a lost response compare the checkpoint and history before attempting another write. For confirmed missing support, use a reconciled full replacement with `checkpoint-set`.

### Read verification results

Wait for the original process to finish and check its exit status. Keep the directory after `Logs:` private. Read the indicated failed check’s log and status file. For a focused pass, confirm the exact package and full test name in the private summary. See [WIP-73](tasks/WIP-73-verification-output.md) for the commands.

### Source for final checks and review

Report both `source_revision` and `source_digest` on each final check and review. The latest verified checkpoint for the current plan revision identifies the source by its base commit and verified digest. A later successful correction check can move the source as described under [early reviews and corrections](#early-reviews-and-corrections). Without a verified checkpoint, the latest complete pair from an applicable session check, successful correction check or final review identifies the source.

The server rejects a check with a conflicting base when a checkpoint exists. A check without both identifiers cannot replace a known pair or satisfy a required check for it. After a verified checkpoint, a late result for another digest stays in history. The server selects the latest report for each name after excluding those late results. This preserves a current pass, failure or invalidation and any approval for the current source.

In this example the plan requires `go test ./...` and all tasks are complete. Supply the actual source identifiers and check times.

```sh
wip session-verify --session-id "$session_id" - <<'REPORT'
{"reporter":"Ada","revision":1,"name":"go test ./...","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:01:00Z","source_revision":"base","source_digest":"digest-A"}
REPORT
wip session-review --session-id "$session_id" - <<'REPORT'
{"reporter":"Lin","revision":1,"decision":"approved","findings":[],"source_revision":"base","source_digest":"digest-A"}
REPORT
```

To switch from A to B after recording a verified checkpoint, save a new verified checkpoint. Here the last checkpoint event ID was 12. Use the actual ID from `checkpoint-show --json`.

```sh
wip checkpoint-set --session-id "$session_id" - <<'REPORT'
{"reporter":"Ada","revision":1,"if_event_id":12,"base_commit":"base","initial_snapshot":"/missing/start","verified_snapshot":"/missing/B","verified_digest":"digest-B","check_refs":[],"environment":{},"next_action":"Run the final suite"}
REPORT
wip session-next --session-id "$session_id"
```

Expect `verify` even if a report for A arrives after the switch. Repeat the check and review above with `digest-B` and fresh check times. Another checkpoint for B preserves those results. Returning to A requires a new checkpoint, fresh checks and a new review. The dashboard, checkpoint and history retain the reported review source.

After invalidation, submit a fresh pass for each pending check. Without a verified checkpoint, mixed digests keep the session at `verify` until all required checks pass on the same pair. Plans without required session checks can establish the first pair in the review.

Earlier sessions remain readable. A session with no reported pair can continue using source-free reports. To bind active work, submit a verified checkpoint or rerun the required checks and report both identifiers on every pass. Then submit a review with the same pair.

### Worktree delivery

When the reviewed changes need transfer, record the independent clean review with `--delivery` and an inert destination label. Use one label for all destinations. The agent applies the changes and runs the destination checks outside wip. A session without delivery follows the ordinary finish path.

```sh
wip session-review --session-id "$session_id" --delivery "/work/project" - <<'REPORT'
{"reporter":"Lin","revision":1,"decision":"approved","findings":[],"source_revision":"base","source_digest":"digest-A"}
REPORT
wip task-list --session-id "$session_id"
wip session-next --session-id "$session_id" --json
```

The review must match the verified source and have no outstanding draft or blocker. It adds two timed tasks after the final review on the same approved revision. The example uses IDs 8 and 9. Take the actual IDs from the task list and use the exact names. Start each step before doing the work and record the actual outcome afterwards.

```sh
apply=$(wip step-start "Apply changes" --delivery-task 8 --actor lead --session-id "$session_id")
# Transfer the verified changes to the destination and compare them.
wip step-finish "$apply" --outcome succeeded --session-id "$session_id"
check=$(wip step-start "Destination testing" --delivery-task 9 --actor tdd --session-id "$session_id")
# Run the required checks against the transferred source.
wip step-finish "$check" --outcome succeeded --session-id "$session_id"
wip session-next --session-id "$session_id"
wip session-finish --session-id "$session_id"
```

A failed, cancelled or interrupted attempt stays in history. Start a fresh step for the same delivery task to retry. Destination testing requires a successful transfer. Both successes must belong to the current clean review. An ordinary step with the same name cannot satisfy either task. Repeated approvals cannot replace a current delivery.

If a task reopens or the source changes, finish any stale open delivery attempt as `interrupted`. Complete outstanding work, repeat verification and record a new clean review with `--delivery`. It reserves fresh IDs. Once opted in, every new final approval in that session must include the destination. A pending draft, pause, blocker or missing check suspends delivery until resolved.

The dashboard, task list, task details and session export show delivery after review. The dashboard updates elapsed time while an attempt is active. The JSON `delivery` object records `review_id`, `destination`, accumulated microseconds from finished attempts in `elapsed_us` and the latest attempt's actor, step ID, timestamps and outcome when available. `session-next` and `session-status` include `delivery_task` for current delivery work. `session-history` retains all attempts. The plan preview and export contain only the approved plan.

#### Choose destination coverage

Use [WIP-77](tasks/WIP-77-destination-verification.md) in the reserved testing step. The worker inspects the checkouts, verification inputs, current decision and all required source reports. The application stores agent reports and never inspects Git, reads the indicated paths or runs the commands. A failed transfer, source mismatch or stale decision stops delivery. Changed reviewed files require fresh source checks and independent review.

Run the full suite unless the project and approved plan explicitly permit reduction, any required consent is recorded, equivalent inputs are proven and no full requirement applies. For a reduced run identify every omitted check by its exact original result and passing event. Keep the fresh rebuild, offline and isolated launch, focused regressions and all mandatory checks in the destination evidence. Recheck the identities, inputs, statuses and whitespace before recording success. On failure retain the logs, finish the attempt with the actual outcome and start a fresh attempt after diagnosis. Never submit reused results as new source passes.

## Retrospective analysis

The invocation log records each authenticated call targeting a known session. Local validation and file errors with a valid session selector appear as client rejections when the server is running. Interrupted calls retain their start time and the observed recovery time. Their duration and response size remain unknown.

Use `wip session-history --session-id "$session_id"` for the workflow timeline. Add a task ID to select events for that task. Event IDs keep the order stable when times tie. The timeline retains earlier handoffs, block reasons and every check report after task retirement or restart. Check events include `recorded_at` and the complete `check_report` with both supplied times and any evidence. The command log contains only invocation metadata. Both views work without a plan and after session finish. A numeric filter with no matching records returns an empty collection.

Tracking begins with successful session creation and includes reads, errors, retries and commands issued while paused or after completion. The [invocation log](ARCHITECTURE.md#command-tracking) persists across restarts. Recording a call never advances work, changes approval or influences `session-next`.

```sh
wip session-history --session-id "$session_id" --commands
wip session-history 3 --session-id "$session_id" --commands --json
```

With `--commands` (`params.commands=true`), return the ordered calls and a summary for the selected session or task. Show counts by command and outcome, total server processing time and response bytes. Keep client validation times separate and omit unknown values from sums. Use the log to see how many queries preceded a claim and where attempts failed. The JSON result contains `commands.rows`, `commands.work` and `commands.other`. Plain history returns `events`. Both include the project and session IDs and any selected task ID.

Return only calls with an invocation ID earlier than the current query. Keep earlier retrospective queries and activity after session completion visible in the log but separate from work totals.

A successful `task-check` can record a failed check. Use linked workflow events and step times alongside the call data to assess progress. Processing time and response size alone cannot establish how much effort the agent spent.

## Human workflow

Open the [local dashboard](../README.md#follow-work-in-the-browser) and follow a session UUID to open its details. The dashboard uses the full browser width and stacks controls on narrow screens. The index groups sessions by exact project ID and shows the most recent activity first.

Under **Projects**, select one or more IDs to follow their sessions. Each count includes all sessions for that project. For example, selecting A and C hides B. **Clear selection** shows all projects. The index keeps your selections as counts and sessions change. If every selected project disappears, the index shows all projects again.

Projects and the session overview show **Completed** in green after finish and **Paused** in yellow during a pause. Otherwise, **Open** in gray means there is no plan. A question round shows **Wait answers** in purple or **Answers submitted** in blue. Open its question icon to view the numbered revision. Other pending plans show **Wait approve** in orange, **Rejected** in red or **Active** in blue after approval. Discarding a draft restores the approved stage. The overview keeps the plan and draft decisions visible.

**Active** and **Completed** show work time beside the stage. The timer starts at `0s` and counts recorded steps and checks across all tasks and the session. Overlap counts once. Pauses, session blockers, pending drafts and idle gaps add no time. A named research step before the first approval counts as recorded work. Waiting for answers or approval without a step adds nothing. A blocked task stops contributing while other work continues. The browser updates running timers each second. Completion freezes the total.

The index, session overview and Activity page update after committed changes. If the browser disconnects, it keeps the last view and refreshes on reconnect. After a server restart, check the endpoint with `wip server-state`.

Expand **Session details** for the issue, worktree and timestamps. Expand a task for its requirements, criteria, examples, checks, attempts and latest handoff. The page shows the current recommendation and distinguishes plan approval from review. The session panel and task details show current agent reports. The timeline includes each attempt and its evidence. The session panel shows the latest review for the current revision. The timeline preserves earlier reviews and findings. The dashboard shows timestamps in the browser's local time zone as `yyyy-MM-dd HH:mm:ss` with a 24-hour clock. Hover over a timestamp to see the exact UTC instant, including any fractional seconds.

Task badges on the session page and in **Full plan** show current progress by stable task ID. A timer starts with the first recorded task step. Overlapping steps and checks count once. Pauses, blocks and gaps between attempts add no time. While an earlier task awaits review, later tasks keep their claims and their timers stop until approval or supersession. A completed task keeps its total, for example `Closed · 2m 00s`. Reopening it and working another 15 seconds brings the total to `2m 15s`. Timers update locally each second, including on a numbered plan. A new task in an open draft gains its badge on approval. If a later revision removes a completed task, its final time stays visible in earlier revisions that contain it. The saved plan and CLI preview remain unchanged.

Select **Full plan** to open the latest revision in a new tab. Pick a numbered revision to keep that selection when a new plan arrives. Above the language controls, select **Session** to return to the session that owns the plan or **Projects** to see the project list. Both links open in the current tab and stay available in either language.

Choose **Activity** beside the session heading to open `/dashboard/session/{id}/activity` in the current tab. The page shows the project, goal, UUID and session state. Choose **Session** to return to `/dashboard/session/{id}` or **Projects** to return to the index. Both pages work before a plan exists and after completion.

The default **Timeline** tab shows workflow events. Select **Call** on an event to jump to its command. **Commands** shows recorded calls and totals. **Steps** shows session and task attempts, their timestamps, outcomes and observed interruptions. Select a task to filter all three tabs. For example, `/dashboard/session/{id}/activity?task=3&view=steps` opens task 3’s steps. Replace `{id}` with the session UUID. Existing bookmarks such as `/dashboard/session/{id}?task=3&view=steps#timeline` redirect to Activity with the same query and fragment. Select **All tasks** to include session-wide steps again. Each expanded task also keeps its own step details. Refresh the browser to see newly logged reads. Browsing leaves session records and invocation counts unchanged.

All three tabs show the newest matching IDs first. Use **Per page** to choose 20, 50 (the default), 100, 250 or 500 entries. Command totals cover all matching calls. Changing the tab, task or page size returns to the newest entries. The first page updates as new records arrive. On older pages, **Previous** and **Next** follow record IDs so the same entries stay in view when the total increases. Bookmark the current URL to return to that position. The CLI history and session exports keep their original order.

On the current pending **Full plan** page, confirm the session UUID and revision before choosing **Approve plan**. The action applies to the stored original, including when you are reading its translation. A stale page cannot approve another revision. Refresh to see the current decision. Loading, translating or refreshing a plan leaves approval unchanged.

On **Projects**, the check icon approves the pending revision shown on that row. To approve several plans, select the session checkboxes across visible groups and choose **Approve**. Each approval runs independently. Question rounds always count as skipped. The result counts approvals and skipped sessions and lists failures. A changed decision clears that selection. Filtering out a session clears its checkbox. A paused session stays paused after approval.

To remove a session in any state, choose the trash icon on **Projects** or **Delete session** in **Session details**. Check the project, issue, UUID and current state. **Cancel** returns without changing anything. **Delete permanently** removes all plan revisions, tasks, steps, checkpoints, reviews, reports, cached translations, events and command records for that UUID. Files on disk stay in place. If the session or its command log changed, review the updated confirmation before trying again. An empty project disappears from the index and `project-list`. Other open session tabs return to the index on refresh.

To delete several sessions, select up to 1,454 checkboxes and choose **Delete**. Review the entire list before choosing **Delete permanently**. If a session or its command log changed, review the updated list and confirm again. If a session disappeared, return to **Projects** and make a new selection. The server deletes the entire reviewed list in one transaction. Any failure leaves every selected session intact.

### Session statistics

Choose **Statistics** on Session to open `/dashboard/session/{id}/stats`. Use **Back to Session** to return. Follow a stage to filter details, or an event or step ID to inspect it in Activity. Reload or choose **Refresh** for a new snapshot. A reload retains the page and stage. If the browser drops keyboard focus, use **Back to Session**. The browser shows local timestamps with exact UTC on hover. Browsing adds no invocation.

```sh
wip session-stats --session-id "$session_id"
wip session-stats --session-id "$session_id" --stage focused_checks --page 2 --json
```

Each report uses one UTC observation instant and one read snapshot. The wall interval runs from `started_at` to `finished_at` or `observed_at`. Durations ending in `_us` are integer microseconds. The readable report rounds down to whole seconds. `active_us` evaluates the existing work timer at the observation instant. Historical reports outside the wall interval still contribute to active work. Subtract `outside_us` to find work within the wall interval. Add `non_work_us` to that value to recover `wall_us`.

A missing clock yields `active_us: null` and `coverage: "missing"`. A recorded zero is numeric. Timed work with untimed review decisions has partial coverage. Otherwise recorded time is measured. An interrupted attempt keeps its observed end. A completed session keeps its wall time and work total across reloads and restarts.

The same snapshot supplies the bounded [reported usage](#reported-usage) summary. Statistics omits `usage` when no samples or gaps exist. A recorded zero remains numeric. Usage can reference a registered testing task or its step in the active revision. It never advances work, approvals or check results.

Each stage counts the union of qualifying intervals. Subtract `overlap_us` from the sum of stage durations to recover active work. For example, claims from 0 to 10 and 7 to 12 seconds, a check from 2 to 4, a pause from 12 to 22 and a retry from 22 to 30 give 20 seconds of implementation and 2 seconds of checks. Subtract 2 seconds of shared time for 20 seconds of work. The remaining 10 seconds are paused. Actor and source totals overlap independently. Missing actors or incomplete source pairs appear as unknown.

The stage keys are `implementation`, `focused_checks`, `full_verification`, `independent_review`, `corrections`, `transfer`, `destination_testing` and `unclassified`. Claims use the task definition for their revision. A registered testing task identifies its round by task and step ID. Older workflows use exact numbered titles such as `Final testing #2` for named session steps and `Final testing #1`, `Full review #1` or `Early review #1` for planned claims. Other named steps remain unclassified.

An attempt is one step, or a historical correction report with no marker step. A paired correction report and step contribute the union of both intervals to a single attempt. Requests, decisions, findings and invalidations keep their event IDs. A failed, cancelled or interrupted attempt followed by another attempt for the same activity in the same revision counts as a retry. Claims use the task ID. Checks and named steps use their scope and name. Review markers, corrections, testing rounds and delivery roles use their recorded identity. Concurrent starts and new rounds are separate attempts.

A linked report keeps its individual check step and the parent `testing_step_id`. Its detail time is clipped to the active intervals of that attempt. A 40-second failed attempt and a 50-second retry separated by a 20-second gap contribute 90 seconds. A nested 10-second check adds no further work. See the [combined regression](tasks/WIP-84-integrated-workflows.md).

The report assigns non-work once in priority order. It counts pauses, recorded blockers, unanswered questions, pending approval, remaining draft holds and unknown gaps. A prerequisite contributes while a step is suspended. Question and approval waits begin with publication and end at an answer, decision, replacement, discard or observation.

Details appear in ascending event order, 50 per page. The stage filter changes only details and their page counts. `page.total` and `page.omitted` describe the selected events. Use `page.next` and `page.previous` for navigation. The report shows up to 24 actor groups, 24 source groups and 256 command groups. It records full group counts and flags labels clipped to 128 UTF-8 bytes. Follow the event links for full records.

Command summaries group by command, outcome and disjoint scope. Workflow calls, retrospective reads, after-finish calls and retrospective reads after finish count once each. Server and client times use milliseconds. Response sizes use bytes. Unknown measurements have separate counts. A successful command can report a failed check. The statistics request is retrospective and excludes itself and later invocations from its summary. Use [command history](#retrospective-analysis) for raw rows.

### Read a plan in Russian

The preview opens in **Original**. To share a fixed revision, use the current server endpoint and replace `/rpc` with `/dashboard/session/<session_id>/plan?revision=<revision>`. Numbered links work for pending, approved, rejected, superseded and discarded revisions, including finished sessions.

Check the provider shown before choosing **Русский**. The server defaults to local LibreTranslate for all sessions. The owner can [select Google Translate](TRANSLATION.md#choose-a-translation-provider) in `wip/config.json` and restart the server. When Google is selected and no matching translation is saved, choosing Russian sends the displayed revision’s prose to Google Translate at `https://translate.google.com`. This includes the goal, context, task summaries and descriptions, requirements, criteria and requested changes. Examples, checks and Markdown code stay local. The server separates recognizable paths, URLs and identifiers from prose. Review the text before sending it. Plain text can contain sensitive information.

If the provider, answer state, approval state or requested changes differ from the open preview, the server stops before sending text. Refresh the preview and read the updated decision before choosing Russian again.

The machine translation has the same task order, IDs, dependencies and approval context. It translates question prompts and labels while preserving the original option IDs. Submitted text stays local. Check the original when a phrase is ambiguous, especially around code. **Original** cancels a pending request and restores the source. Reloading always starts with the original. Selecting Russian again asks the server to check the decision and reuse a saved translation. The private database keeps successful translations without an expiry date, including across tabs and server restarts. Approving unchanged prose reuses the saved result. New revisions and changed feedback need a matching translation. Two tabs can share a request and closing one does not cancel the other. A network failure, [request limit](ARCHITECTURE.md#browser-access) or incomplete response leaves the original visible. If a single sentence exceeds the [local model limits](TRANSLATION.md#choose-a-translation-provider), split it into shorter sentences in the source plan. Choose **Русский** again to retry. The service can change or become unavailable. Use `plan-preview` to save a standalone original for offline reading. Translation leaves approvals, exports and command counts unchanged.
