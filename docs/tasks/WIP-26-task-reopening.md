# WIP-26 — Reopen completed tasks when their acceptance criteria change

P0 · No prerequisites.

Adding a criterion to a closed task currently leaves it closed after approval. The session can finish without a report for the new criterion. Support explicit reopening with `task-reopen <id> --reason <text>` and reopen affected tasks when their obligations change.

## Acceptance criteria

- Close a task, add a criterion and approve the new revision. Confirm that progress decreases, `session-next` returns to implementation and `task-done` rejects missing evidence. The session cannot finish before the new criterion passes and the task closes again.
- Compare the effective criteria, requirements and required checks on individual edits and explicit plan imports. Reopen affected tasks for changed obligations. Cover a shared requirement, a local change, an unrelated task and a reorder that leaves all obligations unchanged.
- Reopen a completed task explicitly without changing the approved plan. Record actor, reason and task ID. Preserve earlier attempts in history and require fresh evidence for the new attempt. Block dependent work until the prerequisite is complete again.
- Reject a stale task version, an already open task and a finished session without partial changes. Race two reopen requests and confirm a single transition. Verify that progress, task state and the dashboard agree after restart.

[Implementation plan](../TASKS.md) · [Requirements and criteria](../WORKFLOW.md#requirements-and-criteria) · [Task progress](../WORKFLOW.md#task-progress) · [Task completion](WIP-12-task-completion.md)
