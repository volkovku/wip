# WIP-12 — Complete a task atomically

Implement `task-done <id>` against the approved criteria and stored agent reports. Update the task, finish the active step and append history in one transaction.

## Acceptance criteria

- For a required check, reject a missing, failed, invalidated or out-of-scope report. Identify which result the agent must supply. Evaluate only stored records.
- Race two completion requests. Persist exactly one completion event and increment progress once.

[Implementation plan](../TASKS.md) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
