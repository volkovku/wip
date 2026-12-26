# WIP-11 — Capture checks against the tested source

Implement `working-tree` and `snapshot` checks with system Git and `os/exec`. Record the mode, command, outcome, checkout, starting revision, SHA-256 source digest, step times and a reference to detailed output. Distinguish manual observations from executed commands.

## Acceptance criteria

- Test modified, staged, deleted and new files, executable bits and symlinks. A plan-only update must leave the source digest unchanged.
- Reject working-tree results when the before and after digests differ. Reject stale evidence at completion.
- Change and restore a live source file while a snapshot check runs. Verify the check reads the captured copy throughout the run.
- Preserve failure details without printing full logs on routine reads.

[Implementation plan](../TASKS.md) · [Plans and evidence](../STACK.md#plans-and-evidence) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
