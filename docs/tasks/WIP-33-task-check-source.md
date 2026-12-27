# WIP-33 — Require task checks on the verified source

P0 · Requires [WIP-12](WIP-12-task-completion.md) and [WIP-30](WIP-30-checkpoint-source.md).

An agent reports a passing task check on snapshot A, then saves a verified checkpoint for B on the same base commit. Today `task-done` accepts the result from A. Require the evidence for the open task to match the verified source at completion.

## Acceptance criteria

- Reproduce A → B through the CLI with a named task check and a criterion. Once B is verified, reject `task-done` until each required report matches both the base commit and digest of B for the current plan revision and task attempt. Identify the first unmet item and explain how to report it again.
- Cover reports for A arriving before and after the checkpoint for B. Keep late reports in history without letting them replace a pass, failure or invalidation on B. A report missing either source identifier cannot satisfy a known pair. Test a conflicting base with the same digest.
- Document and test the order of focused checks, checkpoint updates and task completion between successive tasks. Preserve results across repeated checkpoints for B. Returning to A requires fresh evidence. Advancing to the next snapshot leaves previously completed tasks closed.
- Check the source in the completion transaction. Race a checkpoint update against completion and verify that rejection preserves the claim, step and progress. Check `task-show`, the dashboard and history after restart. Cover tasks without required checks, sessions without a verified source and reopened tasks.

[Implementation plan](../TASKS.md) · [Task progress](../WORKFLOW.md#task-progress) · [Source for final checks and review](../WORKFLOW.md#source-for-final-checks-and-review) · [Agent check reports](../ARCHITECTURE.md#agent-check-reports)
