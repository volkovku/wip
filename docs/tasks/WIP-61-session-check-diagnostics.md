# WIP-61 — Identify the first outstanding session check

When final checks are pending, keep the `verify` action and show the first unmet check in plan order. Use the same applicable reports as the final review gate.

## Acceptance criteria

- Report the position, readable name and missing, failed or invalidated state in the existing reason. Bound long names at a UTF-8 character boundary and quote control characters.
- Show the same reason in text, JSON, status and the dashboard. Keep reads deterministic and preserve the existing response fields.
- Exercise similarly named checks, wrong scope and stale sources in isolated sessions. Advance to review after the final applicable pass.

[Implementation plan](../TASKS.md) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
