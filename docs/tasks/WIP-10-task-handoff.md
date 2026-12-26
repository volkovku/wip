# WIP-10 — Claim, hand off and resume tasks

Add `start`, blocking, resumption and `handoff`. Save decisions, completed work, remaining work and uncertainties. Expose automatic session and task history via `history [id]`.

## Acceptance criteria

- Race two workers for one task. Only one claim succeeds. Reject stale updates with enough information to reload the task.
- Hand the task to a fresh worker. Verify that `show` includes the latest handoff and that earlier handoffs remain in history.

[Implementation plan](../TASKS.md) · [Agent workflow](../WORKFLOW.md#agent-workflow)
