# WIP-10 — Claim, hand off and resume tasks

Implement `task-start <id>`, `task-block <id> --reason <text>`, `task-unblock <id>` and `task-handoff <id> <report>`. Save decisions, completed work, remaining work and uncertainties. Expose automatic session and task history via `session-history [<task_id>] [--commands]`.

## Acceptance criteria

- Race two workers for one task. Only one claim succeeds. Reject stale updates with enough information to reload the task.
- Manually block an open or active task. Preserve its claim and explain the reason in `task-show` and history. Skip it in `session-next` and reject start or completion until the block is cleared.
- Clear only the manual block. Verify that unmet prerequisites still prevent work and the previous task state is preserved.
- Hand the task to a fresh worker. Verify that `task-show` includes the latest handoff and that earlier handoffs remain in history.
- Keep the default timeline limited to workflow events. Check [`--commands`](../WORKFLOW.md#retrospective-analysis) in text and JSON for a session and a single task. Repeat the query and verify that the previous lookup appears once in the log while work totals remain unchanged.

[Implementation plan](../TASKS.md) · [Task progress](../WORKFLOW.md#task-progress) · [Report input](../WORKFLOW.md#report-input)
