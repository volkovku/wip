# WIP-63 — Import an initial plan from standard input

Accept Markdown with `--stdin` on `plan-import` and `plan-validate`. Reuse the same authenticated methods and validation as regular files.

## Acceptance criteria

- Read at most 1 MiB plus one byte. Reject simultaneous file and stream input before reading. Preserve stored validation and incremental commands.
- Stream a complete plan with dependencies into one pending revision. Verify its preview, criteria and checks. Validate without altering workflow state and preserve the approved plan during a draft import.
- Test exact and oversized input, invalid UTF-8, blank input, controls, bad dependencies and duplicate IDs. Keep existing progress and history intact after rejection and track each attempt.

[Implementation plan](../TASKS.md) · [Plan revisions](../WORKFLOW.md#plan-revisions)
