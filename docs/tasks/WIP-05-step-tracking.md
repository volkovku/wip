# WIP-05 — Record steps and transitions

Implement `step-start <name> [--task-id <id>]` and `step-finish <step_id> --outcome <value>`. Use a shared transaction for opening or closing a step, updating the session and appending its event. Use a controllable clock in tests.

## Acceptance criteria

- Exercise success, failure, cancellation, interruption and retry. Preserve earlier attempts and both timestamps on every closed step.
- Start an arbitrary session step and a task step. Return distinct step IDs, retain the supplied names as data and expose both steps in history. Finishing a step leaves its task open.
- Reject an unknown step, a step in another session, an invalid outcome and a second finish without overwriting timestamps or appending events.
- Simulate a failed write and verify that neither the state change nor its event survives. Keep open agent steps unchanged across server restarts until an agent reports a transition.

[Implementation plan](../TASKS.md) · [Steps and notes](../WORKFLOW.md#steps-and-notes) · [Identity and time](../WORKFLOW.md#identity-and-time)
