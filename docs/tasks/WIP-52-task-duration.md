# WIP-52 — Show live and final task durations beside the status in the dashboard

Let a reader see how long each task in the plan has been in progress and how much time a completed task took. Keep the duration visible next to the status without expanding the task or opening the timeline.

## Acceptance criteria

- Show a compact duration beside the existing status in the dashboard's task list and **Full plan** view. For example, show `Active · 2m 15s` during work and `Closed · 4m 30s` after completion. Leave the duration blank when no work has been recorded.
- Update active durations every second without a page reload or a new workflow event. On completion, freeze the total at the recorded finish time. Opening the page later must show the same completed total.
- Derive time from recorded work intervals for the same session and stable task ID. Accumulate attempts across interruptions, handoffs and reopenings. Exclude pauses, blocked time and gaps between attempts. Count overlapping checks only once. Reopening retains the previous total until work resumes.
- With a controlled clock, work for 90 seconds, pause for five minutes, resume for 30 seconds and close the task. Verify a final duration of `2m 00s`. Reopen it and work for 15 more seconds. Verify `2m 15s` after the second completion.
- Check running and completed tasks together after refresh, reconnection and server restart. Verify that long durations remain readable on narrow screens and that rendering the timers leaves the plan, history and task states unchanged.

[Implementation plan](../TASKS.md) · [Identity and time](../WORKFLOW.md#identity-and-time) · [Task progress](../WORKFLOW.md#task-progress) · [Task claims and step transitions](../ARCHITECTURE.md#task-claims-and-step-transitions) · [Human workflow](../WORKFLOW.md#human-workflow)
