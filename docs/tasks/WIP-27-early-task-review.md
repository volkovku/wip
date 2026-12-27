# WIP-27 — Request and record an early review of one task

P1 · Requires [WIP-25](WIP-25-review-source.md).

A worker may need an independent review of the first implementation decision before starting the remaining tasks. The current `session-review` requires all tasks to be complete. Add a task-level review request and record the result through `task-review <id> <report>`.

## Acceptance criteria

- Use a two-task plan. Request early review of the first verified task with the risk to examine and the reported source. Allow focused checks at this point. Have `session-next` recommend review before the second task. Show the request in `task-show` and the dashboard.
- Record reviewer, task ID, plan revision, source, decision and findings. Preserve the pending review or requested corrections across handoff and restart. Reject stale replies and preserve every review attempt in history.
- Approve the first task and continue to the second. Verify that early approval never satisfies the final `session-review` requirement or replaces the full suite. Plans without an early review request continue normally.

[Implementation plan](../TASKS.md) · [Task progress](../WORKFLOW.md#task-progress) · [Final review](WIP-13-session-review.md) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
