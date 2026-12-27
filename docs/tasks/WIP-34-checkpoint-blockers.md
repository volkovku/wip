# WIP-34 — Honor checkpoint blockers when resuming and finishing work

P1 · Requires [WIP-24](WIP-24-session-checkpoints.md) and [WIP-20](WIP-20-session-pause.md).

Save a checkpoint with a `blocker` while a worker holds a task. Today `session-next` recommends continuing the task and the session can finish while the same blocker is still recorded. Make the blocker visible and enforce it until the worker clears it.

## Acceptance criteria

- For the latest checkpoint of the current plan revision, treat `blocker` as a session-wide impediment. In an approved, unpaused session, show the reason and how to update the checkpoint in `session-next`, `session-status` and the dashboard. Cover a checkpoint with and without an unfinished task.
- Reject `task-start`, `task-done` and `session-finish` while blocked, including after a passing suite and approved final review. Preserve claims, steps and prior evidence. Allow the worker to inspect the session, record a handoff and replace the checkpoint.
- Clear the blocker with a newer `checkpoint-set` report containing `next_action` and the expected `if_event_id`. Reject stale updates. Recompute the next action from stored records so that a remaining pause, manual task block, unmet dependency or pending review still applies.
- Test pause and resume, a superseded checkpoint, a new plan revision and a server restart. Keep prior blockers in history. Document when to use a checkpoint blocker, `task-block` or `session-pause` and show how to recover from each.

[Implementation plan](../TASKS.md) · [Session checkpoints](../WORKFLOW.md#session-checkpoints) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence) · [Session state](../WORKFLOW.md#session-state)
