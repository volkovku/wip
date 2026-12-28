# WIP-60 — Move session activity to a separate dashboard page

Open **Activity** from a session to browse its timeline, commands and steps in the same tab.

## Acceptance criteria

- Keep progress, task steps, current reports, plan selection and deletion on the session overview. Show the Activity link before plan import and after completion.
- Show the project, goal, UUID and state on Activity. Keep all three tabs, filtering, newest-first order, command totals and stable page positions. Return to the same session or to Projects.
- Redirect valid session history bookmarks to Activity with their query and fragment. Reject invalid selectors. Apply the dashboard access policy and keep browsing read-only.
- Verify navigation, keyboard focus, live refresh, deletion and narrow layouts in isolated Firefox. Check that five updates move a visible older entry by at most one CSS pixel.

[Implementation plan](../TASKS.md) · [Human workflow](../WORKFLOW.md#human-workflow) · [Firefox regression](../INSTALL.md#isolated-firefox-regression)
