# WIP-31 — Block later tasks during early review and corrections

P1 · Requires [WIP-27](WIP-27-early-task-review.md) and [WIP-28](WIP-28-review-corrections.md).

In an approved two-task plan, close task 1 and request an early review with `task-review`. Even when task 2 depends on task 1, `session-next` recommends review while `task-start 2` and `task-done 2` both succeed.

## Acceptance criteria

- Reject starts and completions of later tasks while an early review is pending. Exercise both CLI commands and their RPC methods with and without a dependency. Cover completion without a claim and with a claim acquired before the request.
- Enforce the rule in the same transaction as the task change. Identify the pending review in the error. Preserve claims, steps, progress and workflow history on rejection. Keep the failed attempt in the command log.
- After `changes_requested`, allow `correction-add`, `correction-check` and a fresh `task-review` request. Keep later work blocked through the last passing correction check and until the reviewer approves the corrected source. A stale reply cannot release the block.
- Restart during review and during corrections. Check that the dashboard, `session-next` and the task commands agree. After approval, allow the next eligible task and retain the final checks and review. Cover plans that never request early review.

[Implementation plan](../TASKS.md) · [Task progress](../WORKFLOW.md#task-progress) · [Early reviews and corrections](../WORKFLOW.md#early-reviews-and-corrections) · [Task claims and step transitions](../ARCHITECTURE.md#task-claims-and-step-transitions)
