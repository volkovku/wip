# WIP-09 — Show progress in a local browser

Serve a project and session index, a session detail page, full plan preview and a timeline with task filters. Show current work, blockers, review state and localized start and finish times.

## Acceptance criteria

- Change a session through the CLI and observe the open page update without manual reload. Verify that switching sessions never mixes their data.
- Check empty, active, interrupted, completed and disconnected views. Render untrusted plan and log text safely. Browsing must leave state unchanged.

[Implementation plan](../TASKS.md) · [Human workflow](../WORKFLOW.md#human-workflow)
