# WIP-32 — Keep plan drafts separate from approved work

P0 · Requires [WIP-07](WIP-07-plan-approval.md) and [WIP-26](WIP-26-task-reopening.md).

Close task 1 in an approved two-task plan, add a criterion to task 1 and reject the change. Today the edit immediately reopens task 1. Rejecting the proposal leaves progress at 0/2. Keep the approved plan and its progress intact until the owner accepts the proposed revision.

## Acceptance criteria

- Start a draft from an approved revision with `plan-draft`. Cover both individual edits and a replacement Markdown import. Show the draft revision and its approval state in `plan-preview`, `plan-export` and the dashboard. Keep the approved revision identifiable throughout.
- Reproduce the rejected criterion change through the CLI. Keep progress at 1/2, preserve task IDs, dependencies, claims, checks and review results, and show the rejection reason on the draft. Allow the agent to revise it or use `plan-discard` to resume the approved plan. Retain the decisions in history.
- On `plan-approve --revision <n>`, activate exactly the previewed draft and apply its changes in one transaction. Reopen only tasks whose obligations changed. Preserve work completed since drafting and recheck restrictions such as removing a task with an open step.
- Reject stale approval and discard requests without partial changes. Test competing decisions and a restart with a pending draft. Verify that the CLI and dashboard agree on the active revision, pending decision and progress. Preserve the initial approval flow for sessions without an approved plan.

[Implementation plan](../TASKS.md) · [Plan revisions](../WORKFLOW.md#plan-revisions) · [Reopening tasks](../WORKFLOW.md#reopening-tasks) · [Plan storage](../ARCHITECTURE.md#plan-revisions)
