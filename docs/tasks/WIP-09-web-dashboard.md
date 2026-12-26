# WIP-09 — Show progress in a local browser

Serve a project and session index, a session detail page, full plan preview and a timeline with task filters. Show current work, blockers, review state and localized start and finish times. Embed templates, CSS and vanilla JavaScript in the executable.

## Acceptance criteria

- Commit a change in a separate CLI process and verify the open page updates via SSE. Rolled-back changes must never appear.
- Disconnect the browser, change the session and reconnect. Verify that the view catches up and switching sessions never mixes their data.
- Check empty, active, interrupted, completed and disconnected views. Render untrusted plan and log text safely. Browsing must leave state unchanged.

[Implementation plan](../TASKS.md) · [Process boundaries](../STACK.md#process-boundaries) · [Human workflow](../WORKFLOW.md#human-workflow)
