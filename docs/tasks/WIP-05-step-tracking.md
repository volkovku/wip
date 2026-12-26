# WIP-05 — Record steps and transitions

Implement a shared transaction for opening or closing a step, updating the session and appending its event. Use a controllable clock in tests.

## Acceptance criteria

- Exercise success, failure, cancellation, interruption and retry. Preserve earlier attempts and both timestamps on every closed step.
- Simulate a failed write and verify that neither the state change nor its event survives. Reconcile interrupted operations after restart without closing a worker's valid ongoing task.

[Implementation plan](../TASKS.md) · [Identity and time](../WORKFLOW.md#identity-and-time)
