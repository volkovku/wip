# WIP-28 — Track review corrections within the approved scope

P1 · Requires [WIP-26](WIP-26-task-reopening.md) and [WIP-27](WIP-27-early-task-review.md).

Today a coordinator who adds a correction through `task-add` must seek plan approval again, even when a finding describes a violation of the agreed behavior. Let the coordinator record an ordered batch of corrections against existing findings while preserving the approved requirements.

## Acceptance criteria

- Record two findings from an early or final review. Link each correction to its finding, affected location, trigger and expected regression check. Show the ordered corrections before remaining implementation work in `session-next`, task details and the dashboard.
- Keep the approved plan intact for corrections within scope. Reject missing or unrelated finding references. Changes to agreed requirements or acceptance criteria still require a new preview and explicit approval. Preserve ordinary `task-add` approval rules.
- Require focused regression evidence for each correction. For early review, return to the requested review before continuing. For final review, require a fresh full-suite pass on the corrected source and another final review before closure. Reject a second approval that skips unresolved work.
- Resume a partially completed batch after restart. Preserve the original findings, correction attempts and later decisions in history. A repeated submission must not create duplicate work for the same finding.

[Implementation plan](../TASKS.md) · [Plan approval](WIP-07-plan-approval.md) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence) · [Human workflow](../WORKFLOW.md#human-workflow)
