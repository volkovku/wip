# WIP-03 — Run one optional dashboard server per machine

Implement the optional `wip serve` command with `net/http`, owner authentication and graceful shutdown. Limit the dashboard to one server per machine independently of the working directory and user data path. Keep the database accessible to concurrent CLI processes.

## Acceptance criteria

- Race two server starts with different working and data directories. Only one succeeds. Verify recovery after a forced exit.
- Confirm CLI access to the same store before, during and after a dashboard run.
- Reject requests from another user and browser requests without credentials. Listen only on loopback.

[Implementation plan](../TASKS.md) · [Process boundaries](../STACK.md#process-boundaries) · [Local operation](../WORKFLOW.md#local-operation)
