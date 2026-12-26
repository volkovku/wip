# WIP-13 — Record final reports and close the session

Use final check reports from `session-verify`, record findings and corrections through `session-review <report>` and close the session with `session-finish`. Integrate these states into `session-next`, the dashboard and history.

## Acceptance criteria

- With every task done, show pending verification first and review next. A blocking finding must lead back to corrective work.
- When an agent invalidates a report after review, request an updated report before closing. Record the finish time once and retain the complete timeline after restart.

[Implementation plan](../TASKS.md) · [Report input](../WORKFLOW.md#report-input) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence) · [Human workflow](../WORKFLOW.md#human-workflow)
