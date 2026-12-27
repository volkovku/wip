# WIP-24 — Resume interrupted work from a session checkpoint

P0 · No prerequisites.

After an interruption the last passing snapshot can differ from the files a worker was editing. Add `checkpoint-set <report>` and `checkpoint-show` so a new worker can recover both states without reading the full timeline.

## Acceptance criteria

- Save the fixed base commit, initial snapshot reference, latest verified snapshot and digest, and any unfinished task with its own starting snapshot. Include the reporter, plan revision, relevant check references, explicit, non-sensitive environment overrides and next action or blocker. Allow the first checkpoint before any check has passed.
- Interrupt task 2 after verifying task 1. Restart the server and recover the same checkpoint in text and JSON. Distinguish the verified source from unfinished edits. Show which snapshot the latest review covered when available.
- Keep the latest checkpoint easy to find from `session-status` and the dashboard. Preserve prior reports in `session-history`. Saving a checkpoint must never approve a plan, complete a task or override a pending check or review.
- Reject a conflicting base commit, a stale update or a task outside the session without replacing the checkpoint. Test with nonexistent snapshot paths and an inert URL. Never inspect the checkout, read a snapshot or capture the process environment.

[Implementation plan](../TASKS.md) · [Task progress](../WORKFLOW.md#task-progress) · [Session state](../WORKFLOW.md#session-state) · [Storage boundary](../ARCHITECTURE.md#storage-boundary)
