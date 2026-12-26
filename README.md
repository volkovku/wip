# wip — Work in progress

`wip` helps agents resume work without reading the whole plan or the previous conversation. The current build provides a local CLI for help and argument validation. The server package can open and migrate the [local SQLite store](docs/STACK.md#persistence).

## Planned service

The first release will use a local server to handle HTTP JSON-RPC requests, store state in SQLite and serve a read-only dashboard.

Agents will provide the project ID, issue, branch, worktree, progress and check results. `wip` will store these records without contacting supplied URLs, accessing Git, inspecting source files or running checks.

Every session command will leave a [local record](docs/WORKFLOW.md#retrospective-analysis) of its timing, outcome and response size. Inspect the records in the dashboard or with `wip session-history --session-id "$session_id" --commands` to identify repeated queries and failed attempts.

## Linux build and smoke test

With Go 1.27 or later, build from the repository root and check local help.

```sh
CGO_ENABLED=0 go build ./cmd/wip
./wip --help
./wip session-start --help
```

Both help commands exit with code 0 and print usage to stdout. Root help lists seven commands. The CLI works offline without a server or a database.

```sh
./wip session-status
./wip project-list --json
```

The first command exits with code 2 because it needs `--session-id`. The second passes validation and exits with code 1 because execution is unavailable in this build. Both write diagnostics to stderr and leave stdout empty.

The CLI also reports execution as unavailable for `./wip server-start --json` and exits with code 1. It leaves stdout empty and creates no database. The [local service](docs/tasks/WIP-03-local-service.md) will open the store before reporting readiness. See the [current CLI behavior](docs/WORKFLOW.md#current-cli).

## Planned CLI

Commands follow the [`wip <resource>-<action>` convention](docs/WORKFLOW.md#command-names). Start the server once per machine. Pass the same `--project-id` for all sessions of a project, even across branches and worktrees. The worktree directory can be absent.

```sh
wip server-start
wip server-state

session_id=$(wip session-start \
  --project-id ader \
  --issue "Preserve link selection across resize" \
  --branch issue/link-navigation \
  --working-tree /src/ader-links)

wip session-status --session-id "$session_id"
wip session-next --session-id "$session_id"
```

Use `wip server-stop` to shut down the server for all sessions. The same session IDs work after restart.

See the [glossary](GLOSSARY.md), [architecture](docs/ARCHITECTURE.md), [technology stack](docs/STACK.md), [workflow](docs/WORKFLOW.md) and [implementation plan](docs/TASKS.md) for the first release.

## Original proposal

The historical examples below use the provisional command name `work`. See the [current command reference](docs/WORKFLOW.md#command-names) for the planned interface.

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

Start with a local Go CLI over the existing Markdown plan. Try `status`, `list`, `next` and `show` first. Reuse the existing HTML preview. Compare this with the [current shell queries](../skills/docs/cli-tools.md#compact-handoff-checks) on a few real features.

Give a fresh worker just the checkout and plan location. Check whether it can identify the next action, recover the right acceptance criteria and recognize a pending review. Measure how much text it reads and how often it needs the full plan.

If the experiment helps, add completion and automatic history. Consider SQLite if concurrent writers, dependencies or history queries justify it. In that design, generate Markdown and HTML from the database. A web interface could later support human review, comments and approval.

### Open questions

- How should a feature be identified across repositories, branches and temporary worktrees?
- How should manual Markdown edits affect task IDs, history and prior approval?
- Where should local history live, and what should survive cleanup of a worktree?
- What should happen if two workers try to complete the same task?
