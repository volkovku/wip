# WIP-20 — Pause and resume a session

Implement `session-pause` and `session-resume`. Record the actor, time and optional pause reason in session history.

## Acceptance criteria

- Pause a session with an active task. Preserve its claim, step IDs, reports and blockers across a server restart. Surface the pause in `session-status`, `session-next` and the dashboard.
- Keep queries available while paused. Reject new work and completion. Resuming restores the same session and lets `session-next` evaluate the outstanding work.
- Reject duplicate transitions and attempts to resume a finished session without appending events. Pausing one session leaves others available.

[Implementation plan](../TASKS.md) · [Session state](../WORKFLOW.md#session-state)
