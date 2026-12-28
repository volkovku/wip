# WIP-57 — Use Tabler across the full browser width

Use the embedded Tabler stylesheet for the local dashboard. Keep the standalone CLI preview self-contained.

## Acceptance criteria

- Check Projects, session details and activity, Full plan in both languages and the deletion confirmation at 1920, 1440, 375 and 320 CSS pixels. Use small gutters across the window. Wrap long values and stack controls on narrow screens. Scroll wide examples inside their own blocks.
- Verify project selection, live updates, task expansion, filtering and paging. Use keyboard controls to navigate between pages, switch languages and approve a pending plan. Confirm that stale deletion requests require another explicit action.
- Verify the local stylesheet follows the dashboard access policy. Keep user data inert and preserve the existing content security policy.

[Implementation plan](../TASKS.md) · [Human workflow](../WORKFLOW.md#human-workflow) · [Technology stack](../STACK.md#libraries)
