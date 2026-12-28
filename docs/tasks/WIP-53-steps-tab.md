# WIP-53 — Move Steps into a dashboard tab alongside Timeline and Commands

Move the session's **Steps** list into the same tab bar as **Timeline** and **Commands**. Keep the session overview compact and let readers switch between events, commands and steps for the same task.

## Acceptance criteria

- Add **Steps** as the third tab on the session page. Match the existing navigation and selected state. Keep **Timeline** as the default. Remove the standalone **Steps** section from the overview and retain step details inside expanded tasks.
- Show all session and task steps in step ID order under **All tasks**. Preserve IDs, names, task associations, outcomes, start and finish times and the observed finish indicator. Show a clear empty state when no steps match.
- Share the task filter across all three tabs. For example, open `?task=3&view=steps`, verify that only task 3's steps appear, then switch to **Commands** and back without losing the selection. Clearing the filter should restore session-wide steps too.
- Preserve the selected tab and filter on reload, live updates and reconnection. Verify that a newly started step appears and its outcome updates on completion. Test empty and completed sessions and confirm that browsing leaves history and command counts unchanged.

[Implementation plan](../TASKS.md) · [Dashboard](WIP-09-web-dashboard.md) · [Steps and notes](../WORKFLOW.md#steps-and-notes) · [Human workflow](../WORKFLOW.md#human-workflow)
