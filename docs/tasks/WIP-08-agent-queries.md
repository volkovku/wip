# WIP-08 — Implement agent queries

Extend `session-status` and add `task-list`, `session-next` and `task-show <id>` using a shared server-side decision function. Define stable JSON fields and error codes. Load only relevant requirements and the latest handoff for a task.

## Acceptance criteria

- Test the [link selection example](../WORKFLOW.md#agent-workflow). The response must distinguish identical targets and include the visibility rule and UI check.
- Repeat every query. Verify identical results, workflow state and event counts with one new [invocation](../ARCHITECTURE.md#command-tracking) per call. Adding unrelated history or command records must not increase the normal task response.
- Run the same task number in two sessions. Confirm that each RPC sends the explicit `session_id` and returns only the selected session's data.
- Verify that `session-next` respects pause and rejection states, manual blocks, dependencies and the latest saved order. Explain why progress is blocked when no task is eligible.

[Implementation plan](../TASKS.md) · [Agent workflow](../WORKFLOW.md#agent-workflow) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
