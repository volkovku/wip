# wip implementation plan

Build a local Go application that lets an agent resume a session and a person follow it in a browser. See [Workflow](WORKFLOW.md) for the proposed commands, data model and decision rules.

Work through the milestones in order. Each checkbox covers one independently verifiable change. Keep the IDs stable when inserting or moving tasks. The checkboxes track development of `wip` itself. The application stores its users' work in SQLite.

## 1. Start a session and find it again

- [ ] **WIP-01 — Set up the Go executable.** Create the Go module, `cmd/wip` entry point and a testable command runner. Document the build and smoke test.
  - Build one executable with `go build ./cmd/wip`. Confirm that `wip --help` works without a running service or a database.
  - Test invalid arguments, exit codes and separation of command output from diagnostics.

- [ ] **WIP-02 — Create the local SQLite store.** Resolve the user's data directory and add versioned migrations for projects, checkouts, sessions, steps and events. Enforce ownership and time constraints in the schema.
  - Test first use, reopen, upgrade and rollback on a failed migration in a temporary data directory.
  - Reject orphan sessions, finish times earlier than start times and closed steps without a finish time. Leave the project checkout untouched.

- [ ] **WIP-03 — Run one service per machine.** Implement `wip serve`, local client discovery, owner authentication and graceful shutdown. Acquire exclusive ownership before opening the database. Keep the ownership mechanism independent of the working directory and user data path.
  - Race two starts from different directories. Only one succeeds. Verify recovery after a forced exit.
  - Test a disconnected client, a rejected connection from another user and a browser request without credentials. Never expose the service on an external interface.

- [ ] **WIP-04 — Register projects and sessions.** Add project creation, checkout registration, session start, lookup and listing. Persist the goal, starting revision and both IDs. Introduce compact text and JSON responses.
  - Create two worktrees for one project and a separate project with the same display name. Resolve each session without relying on the current directory or branch.
  - Restart the service, remove one worktree and confirm its history is readable. Flag the missing checkout before running further checks.

## 2. Give the agent a short answer and the user a full view

- [ ] **WIP-05 — Record steps and transitions.** Implement a shared transaction for opening or closing a step, updating the session and appending its event. Use a controllable clock in tests.
  - Exercise success, failure, cancellation, interruption and retry. Preserve earlier attempts and both timestamps on every closed step.
  - Simulate a failed write and verify that neither the state change nor its event survives. Reconcile interrupted operations after restart without closing a worker's valid ongoing task.

- [ ] **WIP-06 — Store revisioned plans.** Define and document a small Markdown import format for the goal, shared constraints, tasks, examples, acceptance criteria and checks. Add explicit import, export and a full HTML preview backed by SQLite.
  - Import a five-task example, insert a correction and reorder tasks. Preserve existing IDs and references. Reject duplicate IDs without changing the saved plan.
  - Verify that the preview and export show the same revision and requirements. Reject invalid input without losing the previous revision.

- [ ] **WIP-07 — Bind approval to the plan.** Record the approving actor, revision, time and decision. Provide CLI actions to approve, request changes and resolve outstanding questions.
  - Reject approval of a revision superseded after preview. A requirement edit requires fresh approval. Updating progress preserves approval.
  - Prevent task execution while the required approval is missing. Keep earlier decisions available in history.

- [ ] **WIP-08 — Implement agent queries.** Add `status`, `list`, `next` and `show <id>` using a shared decision function. Define stable JSON fields and error codes. Load only relevant requirements and the latest handoff for a task.
  - Test the [link selection example](WORKFLOW.md#agent-workflow). The response must distinguish identical targets and include the visibility rule and UI check.
  - Repeat every query and compare results, state and event counts. Adding unrelated history must not increase the normal task response.

- [ ] **WIP-09 — Show progress in a local browser.** Serve a project and session index, a session detail page, full plan preview and a timeline with task filters. Show current work, blockers, review state and localized start and finish times.
  - Change a session through the CLI and observe the open page update without manual reload. Verify that switching sessions never mixes their data.
  - Check empty, active, interrupted, completed and disconnected views. Render untrusted plan and log text safely. Browsing must leave state unchanged.

## 3. Finish work with evidence

- [ ] **WIP-10 — Claim, hand off and resume tasks.** Add `start`, blocking, resumption and `handoff`. Save decisions, completed work, remaining work and uncertainties. Expose automatic session and task history via `history [id]`.
  - Race two workers for one task. Only one claim succeeds. Reject stale updates with enough information to reload the task.
  - Hand the task to a fresh worker. Verify that `show` includes the latest handoff and that earlier handoffs remain in history.

- [ ] **WIP-11 — Capture checks against the tested source.** Implement task and session checks. Record the command, outcome, checkout, starting revision, source digest, step times and a reference to detailed output. Distinguish manual observations from executed commands.
  - Test modified, staged, deleted and new files, executable bits and symlinks. A plan-only update must leave the source digest unchanged.
  - Detect changes during a check and between verification and completion. Preserve failure details without printing full logs on routine reads.

- [ ] **WIP-12 — Complete a task atomically.** Implement `done <id>` against the approved criteria and current evidence. Update the task, finish the active step and append history in one transaction.
  - Reject missing, failed, stale or wrong-checkout evidence and tell the agent which check to repeat.
  - Race two completion requests. Persist exactly one completion event and increment progress once.

- [ ] **WIP-13 — Verify and review the whole session.** Add final checks, review findings, corrections and explicit session completion. Integrate these states into `next`, the dashboard and history.
  - With every task done, show pending verification first and review next. A blocking finding must lead back to corrective work.
  - Change the code after review and require fresh evidence before closing. Record the finish time once and retain the complete timeline after restart.

## 4. Validate the first release

- [ ] **WIP-14 — Measure a fresh agent's ability to resume.** Use the same feature snapshots with the existing shell queries and with `wip`. Include duplicate link targets, a stale check and a pending final review. Give each worker only the checkout and the plan location or session ID.
  - Record the next action chosen, recovered acceptance criteria, bytes read and number of full-plan reads for each case. Document mistakes alongside the measurements.
  - Verify that the browser shows the same progress and outstanding decision as the CLI at each checkpoint.

- [ ] **WIP-15 — Document and test a clean installation.** Publish an English quick start, CLI and JSON examples, the plan format, data locations, service lifecycle and SQLite backup and restore instructions.
  - Follow the guide with an empty data directory. Start a project, approve a plan, hand off a task, run checks, review and finish.
  - Restore the backup in isolation and compare project and session IDs, step times, plan revisions, evidence references and history.
