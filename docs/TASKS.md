# wip implementation plan

Build a local Go application that lets an agent resume a session and a person follow it in a browser. See the [architecture](ARCHITECTURE.md) for client and server responsibilities, the [technology stack](STACK.md) for library choices and the [workflow](WORKFLOW.md) for examples.

Task IDs stay fixed. Open a task for its acceptance criteria. Each command appears under the task that introduces it. See the [command reference](WORKFLOW.md#command-names) for CLI syntax and JSON-RPC methods.

## 1. Start a session and find it again

- [x] [WIP-01 — Set up the Go executable](tasks/WIP-01-go-executable.md)
- [x] [WIP-02 — Create the local SQLite store](tasks/WIP-02-sqlite-store.md)
- [x] [WIP-03 — Start, inspect and stop the local JSON-RPC server](tasks/WIP-03-local-service.md)
  - `server-start`, `server-state`, `server-stop`
- [x] [WIP-04 — Store a session with agent-supplied metadata](tasks/WIP-04-projects-and-sessions.md)
  - `session-start`, `session-status`
- [x] [WIP-22 — Track every session command for retrospective analysis](tasks/WIP-22-command-tracking.md)
- [x] [WIP-16 — Find projects and sessions](tasks/WIP-16-session-discovery.md)
  - `project-list`, `session-list`

## 2. Give the agent a short answer and the user a full view

- [x] [WIP-05 — Record steps and transitions](tasks/WIP-05-step-tracking.md)
  - `step-start`, `step-finish`
- [x] [WIP-06 — Store revisioned plans](tasks/WIP-06-plan-revisions.md)
  - `plan-import`, `plan-export`, `plan-preview`
- [x] [WIP-17 — Edit individual tasks and their order](tasks/WIP-17-task-editing.md)
  - `task-add`, `task-edit`, `task-delete`, `task-move`
- [x] [WIP-18 — Manage task dependencies](tasks/WIP-18-task-dependencies.md)
  - `dependency-add`, `dependency-remove`, `dependency-list`
- [x] [WIP-19 — Manage requirements and acceptance criteria](tasks/WIP-19-requirements-and-criteria.md)
  - `requirement-add`, `requirement-edit`, `requirement-delete`, `requirement-list`
  - `criterion-add`, `criterion-edit`, `criterion-delete`, `criterion-list`
- [x] [WIP-07 — Bind approval to the plan](tasks/WIP-07-plan-approval.md)
  - `plan-approve`, `plan-reject` and the initial `task-start` claim with an implementation step
- [x] [WIP-08 — Implement agent queries](tasks/WIP-08-agent-queries.md)
  - `task-list`, `task-show`, `session-next`
- [x] [WIP-09 — Show progress in a local browser](tasks/WIP-09-web-dashboard.md)
- [x] [WIP-23 — Manage the dashboard password locally](tasks/WIP-23-dashboard-password.md)
  - `password-set`, `password-status`, `password-clear`
- [x] [WIP-50 — Delete a session from the dashboard](tasks/WIP-50-delete-session.md)
- [x] [WIP-51 — Approve a plan in the dashboard and wait for approval in the CLI](tasks/WIP-51-dashboard-approval.md)
  - `plan-wait` waits for a decision on a specific session and revision.
- [x] [WIP-52 — Show live and final task durations beside the status in the dashboard](tasks/WIP-52-task-duration.md)
- [x] [WIP-53 — Move Steps into a dashboard tab alongside Timeline and Commands](tasks/WIP-53-steps-tab.md)
- [x] [WIP-54 — Show newest entries first and paginate Timeline, Commands and Steps](tasks/WIP-54-dashboard-pagination.md)
- [x] [WIP-55 — Filter and delete sessions from the dashboard index and show local timestamps](tasks/WIP-55-dashboard-projects-and-time.md)
- [x] [WIP-56 — Navigate from a dashboard plan to its session and projects](tasks/WIP-56-plan-navigation.md)
- [x] [WIP-57 — Use Tabler across the full browser width](tasks/WIP-57-tabler-dashboard.md)
- [x] [WIP-59 — Exercise the dashboard in isolated Firefox](tasks/WIP-59-firefox-regression.md)
- [x] [WIP-60 — Move session activity to a separate dashboard page](tasks/WIP-60-session-activity.md)
- [x] [WIP-64 — Manage sessions on Projects and show actual work time](tasks/WIP-64-dashboard-session-actions.md)

## 3. Finish work with evidence

- [x] [WIP-10 — Claim, hand off and resume tasks](tasks/WIP-10-task-handoff.md)
  - Extend `task-start` from WIP-07 and add `task-block`, `task-unblock`, `task-handoff`, `session-history`
- [x] [WIP-20 — Pause and resume a session](tasks/WIP-20-session-pause.md)
  - `session-pause`, `session-resume`
- [x] [WIP-21 — Record comments and decisions](tasks/WIP-21-comments-and-decisions.md)
  - `comment-add`, `decision-add`
- [x] [WIP-11 — Store check results reported by agents](tasks/WIP-11-check-reports.md)
  - `task-check`, `session-verify`
- [x] [WIP-12 — Complete a task atomically](tasks/WIP-12-task-completion.md)
  - `task-done`
- [x] [WIP-13 — Record final reports and close the session](tasks/WIP-13-session-review.md)
  - `session-review`, `session-finish`

## 4. Validate the first release

See the [resume measurements](RESUME.md) and the [installation and recovery guide](INSTALL.md).

- [x] [WIP-14 — Measure a fresh agent's ability to resume](tasks/WIP-14-resume-benchmark.md)
- [x] [WIP-15 — Document and test a clean installation](tasks/WIP-15-installation-guide.md)

## 5. Support the feature, TDD and review workflow

These changes extend the [current workflow](WORKFLOW.md). Priorities indicate delivery order. Each task lists its prerequisites.

### P0 Recovery and completion

- [x] [WIP-24 — Resume interrupted work from a session checkpoint](tasks/WIP-24-session-checkpoints.md)
  - `checkpoint-set`, `checkpoint-show`
- [x] [WIP-25 — Bind final checks and review to the same source](tasks/WIP-25-review-source.md)
  - Extend `session-verify`, `session-review`, `session-next` and `session-finish`.
- [x] [WIP-26 — Reopen completed tasks when their acceptance criteria change](tasks/WIP-26-task-reopening.md)
  - `task-reopen` and automatic reopening when obligations change
- [x] [WIP-30 — Keep late check reports from overriding a verified checkpoint](tasks/WIP-30-checkpoint-source.md)
  - Keep reports for other snapshots in history and require final checks and review on the verified source.

### P1 Review and corrections

- [x] [WIP-27 — Request and record an early review of one task](tasks/WIP-27-early-task-review.md)
  - `task-review` for an optional review before the next task
- [x] [WIP-28 — Track review corrections within the approved scope](tasks/WIP-28-review-corrections.md)
  - Link corrective work to findings and repeat verification and review.
- [x] [WIP-31 — Block later tasks during early review and corrections](tasks/WIP-31-early-review-block.md)
  - Enforce the review required by `session-next` in `task-start` and `task-done`.
- [x] [WIP-49 — Add review tasks without revising the approved plan](tasks/WIP-49-review-tasks.md)
  - Mark review rounds and in-scope fixes in the task list without requesting plan approval again.
- [x] [WIP-66 — Time review rounds and correction work](tasks/WIP-66-review-timing.md)
  - Track review attempts and show work time across the CLI, dashboard and session export.
- [x] [WIP-58 — Track worktree delivery after final review](tasks/WIP-58-worktree-delivery.md)
  - Extend `session-review` and `step-start` to record delivery work.

### P2 Plan migration

- [x] [WIP-29 — Migrate currentwork.md without losing checks or handoff context](tasks/WIP-29-checklist-migration.md)
  - Extend `plan-import`, `plan-export` and `plan-preview`.

## 6. Protect approved work during plan changes and handoffs

### P0 Plan approval and task completion

- [x] [WIP-32 — Keep plan drafts separate from approved work](tasks/WIP-32-plan-drafts.md)
  - Add `plan-draft` and `plan-discard`. Apply proposed changes to active tasks only on `plan-approve`.
- [x] [WIP-33 — Require task checks on the verified source](tasks/WIP-33-task-check-source.md)
  - Match named checks and criterion reports to the verified snapshot before `task-done`.

### P1 Recovery and plan validation

- [x] [WIP-34 — Honor checkpoint blockers when resuming and finishing work](tasks/WIP-34-checkpoint-blockers.md)
  - Keep `session-next`, task transitions and `session-finish` consistent with the latest checkpoint.
- [x] [WIP-35 — Validate a Markdown plan before import](tasks/WIP-35-plan-validation.md)
  - Add `plan-validate` to report import errors, unmapped criteria and effective checks without saving a revision.

## 7. Build and validate a plan through the CLI without a Markdown file

Use the existing [plan revisions](WORKFLOW.md#plan-revisions) and [command naming convention](WORKFLOW.md#command-names). Require `--session-id` and cover text and `--json` output for every command below. Each successful edit saves one pending revision and its event atomically. Reads and rejected edits preserve workflow state. Track all attempts in the command log.

### P0 Plan scope and required checks

- [x] [WIP-36 — Edit the plan goal and description](tasks/WIP-36-plan-edit.md)
  - Add `plan-edit` to set the goal and description independently of the original issue.
- [x] [WIP-37 — Manage required checks for sessions and tasks](tasks/WIP-37-required-checks.md)
  - Add `check-add`, `check-edit`, `check-delete` and `check-list`.

### P1 Examples and validation

- [x] [WIP-38 — Manage task examples and terminal mockups](tasks/WIP-38-task-examples.md)
  - Add `example-add`, `example-edit`, `example-delete` and `example-list`.
- [x] [WIP-39 — Validate a stored plan without a file](tasks/WIP-39-stored-plan-validation.md)
  - Extend `plan-validate` and verify the full workflow from session creation through final review and completion.

## 8. Hand off work and migrate checklists through the CLI

Require `--session-id` and test the CLI and authenticated RPC methods with isolated sessions. Cover text and `--json` output. Follow the [storage boundary](ARCHITECTURE.md#storage-boundary) and [command tracking](ARCHITECTURE.md#command-tracking) rules. Reads and failed edits leave workflow state unchanged. Document each command in the [workflow](WORKFLOW.md) when implemented.

### P1 Handoff and archival

- [x] [WIP-40 — Show the active plan scope in one query](tasks/WIP-40-plan-show.md)
  - Add `plan-show` for the goal, description, shared requirements and session checks.
- [x] [WIP-41 — Export a session with its plan, progress and review evidence](tasks/WIP-41-session-export.md)
  - Add `session-export` to preserve a handoff after a worktree is removed.

### P2 Checklist migration and task ordering

- [x] [WIP-42 — Assign imported criteria to tasks through the CLI](tasks/WIP-42-criterion-map.md)
  - Add `criterion-map` to resolve unmapped criteria without editing a Markdown export.
- [x] [WIP-43 — Add a task and its prerequisite in one revision](tasks/WIP-43-task-add-requires.md)
  - Extend `task-add` with `--requires <task_id>` to enforce sequential work.

## 9. Read a plan in Russian

- [x] [WIP-44 — Translate a dashboard goal on request](tasks/WIP-44-translate-goal.md)
- [x] [WIP-45 — Translate a selected plan revision](tasks/WIP-45-translate-revision.md)
- [x] [WIP-46 — Handle long plans and translation failures](tasks/WIP-46-translation-recovery.md)
- [x] [WIP-48 — Select Google Translate or embedded LibreTranslate in configuration](tasks/WIP-48-embed-libretranslate.md)
- [x] [WIP-47 — Cache plan translations across visits and restarts](tasks/WIP-47-cache-plan-translations.md)

## 10. Streamline agent handoffs

- [x] [WIP-61 — Identify the first outstanding session check](tasks/WIP-61-session-check-diagnostics.md)
- [x] [WIP-62 — Read compact session context](tasks/WIP-62-session-context.md)
- [x] [WIP-63 — Import an initial plan from standard input](tasks/WIP-63-plan-stdin.md)
- [x] [WIP-67 — Collect answers on the plan page before approval](tasks/WIP-67-plan-questions.md)

- [x] [WIP-68 — Read a bounded handoff in one query](tasks/WIP-68-session-context-views.md)

- [x] [WIP-69 — Resume verification from a verified checkpoint](tasks/WIP-69-worker-handoff.md)

- [x] [WIP-70 — Reduce verification startup overhead](tasks/WIP-70-verification-startup.md)
- [x] [WIP-71 — Recover named verification steps](tasks/WIP-71-named-verification-steps.md)
- [x] [WIP-80 — Track repeat final testing after corrections](tasks/WIP-80-repeat-final-testing.md)

- [x] [WIP-72 — Reject incomplete or malformed handoff replays](tasks/WIP-72-handoff-replay.md)

- [x] [WIP-83 — Update checkpoints and submit related checks in fewer calls](tasks/WIP-83-reporting.md)
  - `checkpoint-patch`, `check-batch`

- [x] [WIP-79 — Reduce idle polling while workers run](tasks/WIP-79-idle-coordination.md)

## 11. Verification

- [x] [WIP-65 — Measure and speed up verification](tasks/WIP-65-verification.md)
- [x] [WIP-73 — Show concise verification failures](tasks/WIP-73-verification-output.md)

- [x] [WIP-74 — Review timing and offline translation under load](tasks/WIP-74-load-diagnostics.md)

- [x] [WIP-75 — Compare parcel handoffs across integrated versions](tasks/WIP-75-parcel-handoffs.md)
  - The revised recovery guide yielded 21 of 21 correct actions in the follow-up. Median uncached input fell from 11,636 to 8,703 tokens and median wall time rose from 19,329 to 19,741 ms.

- [x] [WIP-76 — Read session snapshots while recording writes](tasks/WIP-76-query-snapshot.md)
- [x] [WIP-81 — Explain session time, attempts and CLI activity](tasks/WIP-81-session-statistics.md)

- [x] [WIP-77 — Reuse source checks for equivalent deliveries](tasks/WIP-77-destination-verification.md)

- [x] [WIP-78 — Review a risky decision before the first full run](tasks/WIP-78-early-review.md)

## 12. Reported usage

- [x] [WIP-82 — Report token usage and cache efficiency](tasks/WIP-82-token-usage.md)

## 13. Integrated workflows

- [x] [WIP-84 — Verify the combined reporting and review workflow](tasks/WIP-84-integrated-workflows.md)
