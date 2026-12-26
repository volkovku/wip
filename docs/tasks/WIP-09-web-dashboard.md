# WIP-09 — Show progress in a local browser

Add separate browser authentication and serve the dashboard at the root path on the existing loopback listener. Serve a read-only project and session index, a session detail page, full plan preview and a timeline with task filters from the running wip server. Show current work, blockers, review state and localized start and finish times. Embed templates, CSS and vanilla JavaScript in the executable.

## Acceptance criteria

- Submit a change through the CLI over JSON-RPC. Verify the open page updates via SSE after the server commits it. Rolled-back changes must never appear.
- Disconnect the browser, change the session and reconnect. Verify that the view catches up and switching sessions never mixes their data.
- Check empty, active, interrupted, completed and disconnected views. Render URLs and evidence references as inert text. Assert that viewing a report or plan sends no requests to supplied URLs and leaves stored state unchanged.
- Show the [command log and summary](../WORKFLOW.md#retrospective-analysis) on demand for active and completed sessions. Compare task filters and totals with the shared query. Opening, refreshing and reconnecting the page must leave invocation counts unchanged.

[Implementation plan](../TASKS.md) · [Process boundaries](../STACK.md#process-boundaries) · [Human workflow](../WORKFLOW.md#human-workflow)
