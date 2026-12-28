# WIP-42 — Assign imported criteria to tasks through the CLI

P2 · Requires [WIP-19](WIP-19-requirements-and-criteria.md), [WIP-29](WIP-29-checklist-migration.md) and [WIP-39](WIP-39-stored-plan-validation.md).

A checklist has two tasks and a shared acceptance criteria section. Import succeeds, but approval is blocked until the owner identifies which task covers each criterion. Let the agent record those assignments directly in the stored plan.

## Acceptance criteria

- Extend stored `plan-validate` output with numbered unresolved entries in source order. Keep the existing `unmapped` text, status and exit codes. Give identical entries distinct one-based numbers within the reported revision. List each criterion under a subheading separately and preserve its heading context and continuation lines. Keep fenced examples literal.
- Add `criterion-map <item> --task-id <id> --revision <n> --session-id <id>` and `criterion.map`. Require the latest visible proposal and an explicit destination task ID. Move only the selected entry into a new task criterion with a fresh stable ID. Return the criterion ID and new revision in JSON.
- Save the pending revision and mapping event atomically. Preserve other entries, existing IDs, task order, dependencies, checks and imported checkpoint text. Reject stale revisions, unknown items and missing tasks without partial changes. A retry against the old revision must never assign a different item.
- Keep validation at `unresolved` and block approval until the last entry is mapped. Update the CLI diagnostic and preview to explain how to map the remaining entries. After the last mapping, remove the empty section and require explicit approval. Preserve draft isolation and the existing rules for reopening tasks.
- Test a checklist with duplicate bullets, criteria grouped under subheadings and a previously mapped criterion. Import once, map entries across a restart, validate, preview and approve without exporting or reimporting. Confirm the original file is unchanged and that `task-done` requires a passing report for each newly assigned criterion on an open task.

[Implementation plan](../TASKS.md) · [Migrating a checklist](../WORKFLOW.md#migrating-a-checklist) · [Requirements and criteria](../WORKFLOW.md#requirements-and-criteria) · [Reopening tasks](../WORKFLOW.md#reopening-tasks)
