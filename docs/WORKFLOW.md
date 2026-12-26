# wip — Work in progress

`wip` helps a coding agent resume a feature from a short, reliable description of what to do next. A person can follow the same work in a browser, inspect the full plan and see which checks support a completion claim.

This document defines the first release behavior for the [implementation tasks](TASKS.md). See the [technology stack](STACK.md) for implementation choices and the [original proposal](../README.md#original-proposal) for background.

## Local operation

One installation of `wip` serves all projects on a machine. Each CLI invocation opens the current user's SQLite database directly. CLI commands work independently of the dashboard, including plan preview and verification.

Run `wip serve` to open a read-only dashboard for the current user's projects. Bind to loopback and authenticate browser access. A second server must fail clearly, even when launched from another checkout or data directory. Other users cannot attach to the running server. Stopping it leaves CLI sessions and ongoing work intact.

Store `wip.db` and private evidence files in the user's local application data directory. The CLI and dashboard use the same path.

| Platform | Data directory |
| --- | --- |
| Linux | `$XDG_DATA_HOME/wip` or `~/.local/share/wip` |
| macOS | `~/Library/Application Support/wip` |
| Windows | `%LOCALAPPDATA%\wip` |

SQLite is authoritative for plans, progress, decisions, checks and history. Markdown imports create explicit revisions. Markdown exports and HTML previews render a selected revision. Editing an export has no effect until someone imports it. Removing a worktree leaves the session and its history intact.

## Identity and time

| Record | Meaning |
| --- | --- |
| Project | A project has a stable `project_id` and can register multiple checkouts. Moving a directory or switching branches preserves its identity. |
| Session | One work effort that may span several agent conversations. It has a globally unique `session_id`, a required `project_id`, a goal, a checkout and a starting Git revision. |
| Task | A unit of planned work. Its stable ID is unique within the session. Display order is independent of identity. |
| Step | One attempt at an activity such as planning, approval, implementation, verification, review or handoff. It belongs to a session and optionally to a task. |
| Event | A timestamped record of a transition, with its actor and affected IDs. Append it in the same transaction as the change. |

Record `started_at` and `finished_at` for sessions and every step. Store UTC instants and expose RFC 3339 timestamps in the CLI and API. Display dates and times with a time zone in the browser. Only open records can have a null finish time. An instantaneous action can start and finish at the same instant.

Failed, cancelled and interrupted attempts retain both timestamps. If the end of an interrupted attempt is unknown, record when the interruption was detected and label that time as observed. A retry gets a new step ID. Order events by a persistent sequence when timestamps tie.

## Agent workflow

Use the distinction in [Taskledger](https://pypi.org/project/taskledger/) between a workflow decision and the next implementation task. A pending review can be the next action even when every task is complete.

The following example works with the dashboard offline. It abbreviates the project and session UUIDs returned by the first two commands as `p1` and `s1`.

```sh
wip project add --name Ader --checkout /src/ader
wip session start --project p1 --checkout /src/ader --goal "Link navigation"
wip --session s1 plan import currentwork.md
wip --session s1 preview
```

The owner reviews the preview and approves its exact revision with `wip --session s1 approve --revision 1`. After two tasks are complete, a fresh agent receives only the session ID.

```text
$ wip --session s1 next
Link navigation · 2/5 tasks complete
Agent · Start #3 Preserve link selection across resize
Details available via wip --session s1 show 3

$ wip --session s1 show 3
#3 Preserve link selection across resize
Select the second of two links with the same target.
Resize the terminal. If the occurrence stays visible, recompute its position.
Otherwise close the preview and clear the selection.
Check the highlight and counter through the reader UI.
```

| Command within a session | Result |
| --- | --- |
| `status` | Goal, stage, progress, blockers, last verified state and whether it is still current |
| `list` | One line per task with its stable ID, status and summary |
| `next` | One action, who can take it and why, or an explicit blocked or complete result |
| `show 3` | Task, relevant shared requirements, examples, acceptance criteria, required checks and latest handoff |
| `start 3` | Claim the task and open an implementation step |
| `check 3` | Run and record the task's required checks from the bound checkout |
| `done 3` | Validate the recorded evidence and close the task atomically |
| `handoff 3` | Record progress, decisions, remaining work and uncertainties for the next worker |
| `history [task-id]` | Session or task timeline with references to detailed evidence |
| `preview` | Full plan with its revision and approval state, also available in the browser |
| `verify` | Run final checks on the combined work |
| `review` | Record a review decision and any findings on the verified revision |
| `finish` | Recheck completion conditions and close the session |

Support `--json` for agents. Include `project_id` and `session_id` in JSON session responses. Reject conflicting project and session selectors. Never guess which of several active sessions a caller means.

## Decisions and evidence

Evaluate `next` without changing state. For the same stored state and checkout contents, return the same decision. Use this order.

1. Request a missing plan or approval of the current revision. Show unresolved questions or blockers that prevent progress.
2. Resume an active task or handoff, including a failed or missing check. Otherwise choose the first eligible task in plan order. If none can proceed, explain what blocks the remaining work.
3. When all tasks are closed, request outstanding session checks, then the required review. Route unresolved findings back to corrective work.
4. Recommend `finish` when the approved plan, final checks and required review all apply to the current work. Report a completed session against its recorded final snapshot.

Bind approval to the plan's requirements, task definitions and acceptance criteria. Changing those requires a new approval. Updating progress leaves the approval intact.

Bind each check to the checkout, starting revision and digest of the tested source, including non-ignored new files. Keep plan metadata outside that digest. Record the verification mode with the result.

- `working-tree` runs a task check in place. Compare source digests before and after the run. Reject a mismatch. Matching digests cannot rule out a temporary edit that was reverted during the check.
- `snapshot` runs final automated checks on an isolated copy of the combined source. Verify the copy against the recorded digest before running checks and compare the live source with that digest before accepting the result.

Recheck freshness at completion. Preserve stale results in history and name the check to repeat. A later task can change the source without erasing earlier task history.

## Human workflow

The dashboard lists projects and sessions, including completed sessions. A session page shows the current action, owner, blockers, task progress, plan revision and last verified state. Expand a task to inspect its criteria, attempts, timestamps, failures and review findings. Refresh progress while the page is open. Browsing history or previewing a plan never claims work or grants approval.
