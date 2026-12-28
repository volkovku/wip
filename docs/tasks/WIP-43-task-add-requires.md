# WIP-43 — Add a task and its prerequisite in one revision

P2 · Requires [WIP-17](WIP-17-task-editing.md), [WIP-18](WIP-18-task-dependencies.md) and [WIP-32](WIP-32-plan-drafts.md).

If a fixture task is blocked, `session-next` can select the next independent task in display order. A test that needs the fixture must wait. Let the agent express that dependency when creating the test task.

## Acceptance criteria

- Extend `task-add --summary <text> [--details <text>] --session-id <id>` with optional `--requires <task_id>` and `task.add` with the corresponding `requires` field. Accept one existing prerequisite in the selected proposal. Keep `dependency-add` available for additional prerequisites.
- Append the task and save its dependency in one pending revision with one event. Preserve the stable task ID on stdout and include the prerequisite ID in JSON. Without the flag, preserve existing behavior, including creating the first task from the issue.
- Reject invalid, unknown, retired or self-referencing prerequisite IDs. A failed request must leave no new plan, task, dependency or workflow event. Verify that a prerequisite added in the same draft is eligible and that discarding the draft leaves active work unchanged.
- Build a three-task chain using the returned IDs. Compare the prerequisite IDs in validation, preview, export and `dependency-list` with those in an equivalent plan built using separate commands.
- After approval, block the first task. Expect `session-next` to report `blocked` and both `task-start` and `task-done` to reject the second and third tasks. Move the third task to the first position, approve the change and restart. Unblock the original first task and verify that each completion unlocks only the next task in the chain.

[Implementation plan](../TASKS.md) · [Task editing and dependencies](../WORKFLOW.md#task-editing-and-dependencies) · [Task progress](../WORKFLOW.md#task-progress) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
