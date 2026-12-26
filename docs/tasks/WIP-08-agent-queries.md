# WIP-08 — Implement agent queries

Add `status`, `list`, `next` and `show <id>` using a shared decision function. Define stable JSON fields and error codes. Load only relevant requirements and the latest handoff for a task.

## Acceptance criteria

- Test the [link selection example](../WORKFLOW.md#agent-workflow). The response must distinguish identical targets and include the visibility rule and UI check.
- Repeat every query and compare results, state and event counts. Adding unrelated history must not increase the normal task response.

[Implementation plan](../TASKS.md) · [Agent workflow](../WORKFLOW.md#agent-workflow) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
