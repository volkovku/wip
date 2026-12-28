# WIP-49 — Add review tasks without revising the approved plan

P1 · Requires [WIP-28](WIP-28-review-corrections.md), [WIP-31](WIP-31-early-review-block.md) and [WIP-32](WIP-32-plan-drafts.md).

An automated review can uncover work needed to meet an approved requirement. Today `task-add` creates a draft and `correction-add` leaves that work out of `task-list`. Let the coordinator add each review round and each actionable finding to the same session's task list without another plan decision.

## Acceptance criteria

- Add an explicit flag such as `task-add --review-task` and a matching `task.add` field. Give each review task a stable ID and a visible marker in CLI text, JSON, the dashboard and the session export. Preserve ordinary `task-add` behavior.
- Keep the approved revision, its preview and export, completed tasks and any pending draft unchanged. Restrict the flag to review work within the approved scope. Changes to requirements or acceptance criteria still need a revised plan and explicit approval.
- Exercise a review with two findings. Show `Review #1`, `Restore focus after resize`, `Handle an empty list` and `Review #2` in execution order. Link each fix to the decision event ID and original finding number. A clean round adds no fixes. Retries and restarts must preserve IDs and progress without duplicates.
- Use the existing review decisions and correction checks to advance these tasks. A completed review can request changes. A failed check keeps its fix pending. Keep `task-list`, `task-show` and `session-next` consistent without requiring a second implementation claim or duplicate evidence.
- Test early and final reviews through the CLI and RPC. Allow the review and its fixes to proceed while later slices remain blocked. An open review task must allow its own decision. Require fresh final checks after fixes and a clean independent review of the verified source before `session-finish`.

[Implementation plan](../TASKS.md) · [Plan revisions](../WORKFLOW.md#plan-revisions) · [Reviews and corrections](../WORKFLOW.md#early-reviews-and-corrections) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
