# WIP-58 — Track worktree delivery after final review

Use an explicit destination label on a clean, source-bound final review to track external transfer and testing. Keep the approved plan and ordinary session completion behavior.

## Acceptance criteria

- Record Apply changes and Destination testing in that order. Require a successful first step before testing and both successes before finish. Preserve IDs and attempts across retries and restarts.
- Reject stale, duplicate and premature transitions. Keep failed attempts in history. A new review after a source change needs fresh delivery IDs.
- Show both tasks, actor, progress and elapsed time in the CLI, session export and dashboard. Confirm live updates and preserve the original plan preview.
- Exercise authenticated commands with a nonexistent destination and confirm the application treats the label as text.

[Implementation plan](../TASKS.md) · [Worktree delivery](../WORKFLOW.md#worktree-delivery) · [Review tasks](WIP-49-review-tasks.md)
