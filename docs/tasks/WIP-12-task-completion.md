# WIP-12 — Complete a task atomically

Implement `done <id>` against the approved criteria and current evidence. Update the task, finish the active step and append history in one transaction.

## Acceptance criteria

- Reject missing, failed, stale or wrong-checkout evidence and tell the agent which check to repeat.
- Race two completion requests. Persist exactly one completion event and increment progress once.

[Implementation plan](../TASKS.md) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
