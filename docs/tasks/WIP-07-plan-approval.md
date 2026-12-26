# WIP-07 — Bind approval to the plan

Implement `plan-approve --revision <n>` and `plan-reject --revision <n> --reason <text>`. Record the actor, revision, time, decision and requested changes in history.

## Acceptance criteria

- Reject either action on a revision superseded after preview. Require a nonblank reason for rejection. A requirement edit requires fresh approval. Updating progress preserves approval.
- Reject a plan with specific feedback. Verify that `session-next` requests corrections, the preview shows the feedback and a later approval preserves the rejection in history.
- Reject a task start transition while the required approval is missing. Keep earlier decisions available in history.

[Implementation plan](../TASKS.md) · [Plan revisions](../WORKFLOW.md#plan-revisions) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
