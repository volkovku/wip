# WIP-17 — Edit individual tasks and their order

Implement `task-add`, `task-edit`, `task-delete` and `task-move` on the same revisioned plan used by Markdown import and preview.

## Acceptance criteria

- Add a task to an empty plan or an existing revision. Return its stable ID. Allow a summary or details edit without overwriting omitted fields.
- Move a task to the first, middle and last positions. Preserve all IDs, links and history. Verify that `task-list`, `session-next`, `plan-preview` and `plan-export` agree on the new order.
- Reject invalid positions and deletion of active tasks or tasks referenced by dependencies. Removing an eligible task preserves prior revisions and history. Never reuse its ID.
- Commit each change, revision and event atomically. Require approval of the changed plan. A rejected edit leaves all three unchanged.

[Implementation plan](../TASKS.md) · [Task editing and dependencies](../WORKFLOW.md#task-editing-and-dependencies)
