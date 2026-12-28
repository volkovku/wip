# WIP-55 — Filter and delete sessions from the dashboard index and show local timestamps

Let users follow sessions across several projects on the dashboard, delete a chosen session and read timestamps in a consistent local format.

## Acceptance criteria

- On the dashboard index, let users select multiple projects by exact project ID. With projects A, B and C, selecting A and C shows sessions from both and hides B. Clearing the selection shows all projects. Keep the selection during live updates.
- Show a visible **Delete session** action beside each session on the dashboard index, with or without a project filter. Open the confirmation for that UUID directly from the list. Keep the action in **Session details** as well. Follow the [confirmation and deletion rules](WIP-50-delete-session.md). Verify with two sessions sharing an issue title that only the confirmed UUID disappears. Refresh the project counts and keep the other selected projects visible.
- Display every dashboard timestamp in the browser's local time zone as `yyyy-MM-dd HH:mm:ss` with a 24-hour clock and leading zeros. Apply the format on initial load and after live updates. Keep the exact UTC instant available on hover.
- Test the same instant in two browser time zones with different locale settings. For `2026-01-02T03:04:05Z`, expect `2026-01-02 03:04:05` in UTC and `2026-01-01 22:04:05` in America/New_York. Check the index, session details, Timeline, Commands and Steps.
- Document the project filter and timestamp format in the [human workflow](../WORKFLOW.md#human-workflow).

[Implementation plan](../TASKS.md)
