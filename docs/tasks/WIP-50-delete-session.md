# WIP-50 — Delete a session from the dashboard

Let a user remove an unwanted session from the local dashboard. A user should be able to distinguish two sessions with the same issue and delete only the intended one.

## Acceptance criteria

- Offer **Delete session** for a single session. Before deletion, show its project, issue, UUID and current state. Explain which data will be lost and require explicit confirmation. Cancel or dismiss the dialog without changing any records.
- Delete the selected session and its stored plan revisions, tasks, checkpoints, reports, history and command log in one transaction. Preserve other sessions, worktrees, snapshots and exported files. Roll back fully on failure and show an actionable error.
- Apply the [dashboard access rules](../ARCHITECTURE.md#browser-access). Require a same-origin request for the confirmed UUID. Opening a link, refreshing a page or retrying a stale request must never delete another session. If the session changes before confirmation, show its current state and ask again.
- Refresh the dashboard index and project counts after success. Handle an already open tab and old session links gracefully. Verify that `session-list` and `project-list` agree with the dashboard after a server restart.
- Test open, paused and finished sessions with isolated data. Include duplicate issue titles, cancellation, concurrent updates, deleting the last session in a project and a repeated delete request. Update the dashboard documentation to describe this write operation.

[Implementation plan](../TASKS.md) · [Human workflow](../WORKFLOW.md#human-workflow) · [Finding a session](../WORKFLOW.md#finding-a-session) · [Storage boundary](../ARCHITECTURE.md#storage-boundary)
