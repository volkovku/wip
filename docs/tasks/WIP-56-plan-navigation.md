# WIP-56 — Navigate from a dashboard plan to its session and projects

Return to the session or project list from **Full plan**.

## Acceptance criteria

- Show **Projects / Session** above the language controls on latest and numbered plans. Keep both links keyboard accessible on narrow screens, in both languages and for every approval state.
- Open the project index at `/dashboard/` and the displayed session at `/dashboard/session/{id}` in the current tab. Verify the UUID with two sessions that share an issue title.
- Preserve plan actions. Browsing adds no workflow events or command records. The standalone `plan-preview` contains neither link.

[Implementation plan](../TASKS.md) · [Human workflow](../WORKFLOW.md#human-workflow)
