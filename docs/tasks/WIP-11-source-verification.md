# WIP-11 — Capture checks against the tested source

Implement task and session checks. Record the command, outcome, checkout, starting revision, source digest, step times and a reference to detailed output. Distinguish manual observations from executed commands.

## Acceptance criteria

- Test modified, staged, deleted and new files, executable bits and symlinks. A plan-only update must leave the source digest unchanged.
- Detect changes during a check and between verification and completion. Preserve failure details without printing full logs on routine reads.

[Implementation plan](../TASKS.md) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
