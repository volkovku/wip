# WIP-12 — Complete a task atomically

Implement `task-done <id>` against the approved criteria and stored agent reports. Update the task, finish the active step and append history in one transaction.

## Acceptance criteria

- For a required check, reject a missing, failed, invalidated or out-of-scope report. Identify which result the agent must supply. Evaluate only stored records.
- Use the shared task eligibility check before completion. Reject a manual block or any unmet current prerequisite, even with an active claim. Verify that clearing a manual block alone cannot bypass a prerequisite.
- Race two completion requests. Persist exactly one completion event and increment progress once.

[Implementation plan](../TASKS.md) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
