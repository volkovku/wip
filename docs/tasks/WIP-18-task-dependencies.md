# WIP-18 — Manage task dependencies

Implement `dependency-add`, `dependency-remove` and `dependency-list`. Each dependency identifies a task and one prerequisite in the same session.

## Acceptance criteria

- Add two prerequisites and list their IDs and states. Reject missing tasks, self-dependencies, duplicates and cycles without changing the plan.
- After approval, keep a task out of `session-next` and reject `task-start` until every prerequisite is complete. Explain unmet prerequisites in `task-show`.
- Remove a dependency without changing either task's status. Verify that manual blocks survive dependency removal and that listing leaves the revision unchanged.

[Implementation plan](../TASKS.md) · [Task editing and dependencies](../WORKFLOW.md#task-editing-and-dependencies) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
