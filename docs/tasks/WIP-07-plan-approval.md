# WIP-07 — Bind approval to the plan

Record the approving actor, revision, time and decision. Provide CLI actions to approve, request changes and resolve outstanding questions.

## Acceptance criteria

- Reject approval of a revision superseded after preview. A requirement edit requires fresh approval. Updating progress preserves approval.
- Prevent task execution while the required approval is missing. Keep earlier decisions available in history.

[Implementation plan](../TASKS.md) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
