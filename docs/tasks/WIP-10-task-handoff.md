# WIP-10 — Claim, hand off and resume tasks

Implement `start`, `task-block <id> --reason <text>`, `task-unblock <id>` and `handoff <id> <report>`. Save decisions, completed work, remaining work and uncertainties. Expose automatic session and task history via `history [id]`.

## Acceptance criteria

- Race two workers for one task. Only one claim succeeds. Reject stale updates with enough information to reload the task.
- Manually block an open or active task. Preserve its claim and explain the reason in `show` and history. Skip it in `next` and reject start or completion until the block is cleared.
- Clear only the manual block. Verify that unmet prerequisites still prevent work and the previous task state is preserved.
- Hand the task to a fresh worker. Verify that `show` includes the latest handoff and that earlier handoffs remain in history.

[Implementation plan](../TASKS.md) · [Task progress](../WORKFLOW.md#task-progress) · [Report input](../WORKFLOW.md#report-input)
