# WIP-29 — Migrate currentwork.md without losing checks or handoff context

P2 · Requires [WIP-24](WIP-24-session-checkpoints.md) and [WIP-26](WIP-26-task-reopening.md).

The first import of a legacy checklist skips `## Checkpoint` and leaves shared criteria and checks in a text block. Reimporting a native export also drops dependencies. Provide a migration path that makes omissions visible before approval.

## Acceptance criteria

- Test both `## Implementation` and `## Ordered implementation` with checked and unchecked items, indented details, shared constraints, a mockup and fenced checkbox examples. Preserve the intended task order and distinguish imported completion notes from verified reports.
- Expose shared requirements, mapped criteria and required checks through `task-show`. Verify that a missing task report prevents `task-done` and a missing session check prevents final review. When ownership is ambiguous, ask for an explicit mapping before assigning a criterion to a task.
- Retain the checkpoint as reported context for the next worker, including unrecognized text. Never infer approval, a passing check or a completed review from imported prose. Show unresolved mappings before approval and keep the original file untouched.
- Export, reorder and reimport with stable IDs. Preserve dependencies, prior history and unaffected task states. Require fresh approval for changed scope. Explain how to migrate a repeated legacy import without matching tasks by position. Reject ambiguous identities or broken dependencies atomically.

[Implementation plan](../TASKS.md) · [Plan revisions](../WORKFLOW.md#plan-revisions) · [Dependencies](../WORKFLOW.md#task-editing-and-dependencies) · [Storage boundary](../ARCHITECTURE.md#storage-boundary)
