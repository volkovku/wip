# WIP-66 — Time review rounds and correction work

P1 · Requires [WIP-49](WIP-49-review-tasks.md), [WIP-52](WIP-52-task-duration.md) and [WIP-64](WIP-64-dashboard-session-actions.md).

## Acceptance criteria

- Start the selected correction with `step-start --review-task` and actor `tdd`. Use actor `review` for early and full rounds. Show the attempt without an implementation claim or plan change.
- Reject a competing or out-of-order start. Keep a failed, cancelled or interrupted attempt in history and allow a fresh retry. Only a passing correction or a matching review decision closes the marker. A decision requesting changes closes the round.
- Count overlapping work once. Exclude pauses, blocks, draft waits and idle gaps. Match reported correction checks by decision and finding. Preserve untimed history and distinguish unknown time from measured zero.
- Compare CLI text, JSON, session export and dashboard on the same session. Check live updates, paused and resumed clocks, retries and final totals after reload and restart. Verify the approved preview contains only plan work.

[Implementation plan](../TASKS.md) · [Review tasks](../WORKFLOW.md#review-tasks) · [Task claims and step transitions](../ARCHITECTURE.md#task-claims-and-step-transitions)
