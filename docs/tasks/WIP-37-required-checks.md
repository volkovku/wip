# WIP-37 — Manage required checks for sessions and tasks

P0 · Requires [WIP-32](WIP-32-plan-drafts.md) and [WIP-33](WIP-33-task-check-source.md).

A task description says to run the full suite. Today the agent can report that run with `session-verify`, yet the plan can reach final review without it. Let the agent declare the required suite and focused checks through the CLI.

## Acceptance criteria

- Add `check-add <name>`, `check-edit <name> --new-name <new-name>`, `check-delete <name>` and `check-list` with matching `check.*` methods. Use session scope by default and `--task-id <id>` for one task. Return the scope, revision and ordered names on reads. Keep reporting results through `task-check` and `session-verify`.
- Identify each check by scope and the existing case-sensitive, whitespace-normalized name. Allow the same name in different scopes. Reject blank names, unknown tasks, missing targets and duplicate additions or renames within a scope. Preserve position on rename. For repeated names in imported lists, edit or remove the whole logical check.
- Use the existing shared and local Checks sections. Removing the last check clears that section. Compare lists, preview, export and reimport with an equivalent Markdown plan. Verify that editing a draft leaves active checks and reports intact. On approval, apply the existing reopening rules for local and shared changes.
- Require a focused check before `task-done` and a suite before final review and `session-finish`. Test a wrong scope, a failed run, a stale source and a fresh pass. Verify the next action, task details, dashboard and earlier reports after restart. A check definition alone creates no evidence.

[Implementation plan](../TASKS.md) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence) · [Reopening tasks](../WORKFLOW.md#reopening-tasks) · [Agent check reports](../ARCHITECTURE.md#agent-check-reports)
