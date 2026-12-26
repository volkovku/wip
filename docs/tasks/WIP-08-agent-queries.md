# WIP-08 — Implement agent queries

Extend `session-status` and add `list`, `next` and `show <id>` using a shared server-side decision function. Define stable JSON fields and error codes. Load only relevant requirements and the latest handoff for a task.

## Acceptance criteria

- Test the [link selection example](../WORKFLOW.md#agent-workflow). The response must distinguish identical targets and include the visibility rule and UI check.
- Repeat every query and compare results, state and event counts. Adding unrelated history must not increase the normal task response.
- Run the same task number in two sessions. Confirm that each RPC sends the explicit `session_id` and returns only the selected session's data.
- Verify that `next` respects pause and rejection states, manual blocks, dependencies and the latest saved order. Explain why progress is blocked when no task is eligible.

[Implementation plan](../TASKS.md) · [Agent workflow](../WORKFLOW.md#agent-workflow) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
