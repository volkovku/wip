# WIP-30 — Keep late check reports from overriding a verified checkpoint

P0 · Requires [WIP-25](WIP-25-review-source.md).

An agent saves a verified checkpoint for snapshot B. A delayed `session-verify` report then records a passing suite for A on the same base commit. Outside a correction cycle, the server now accepts `session-review` for A and lets `session-finish` close the session while the checkpoint still identifies B.

## Acceptance criteria

- Reproduce both arrival orders through the CLI on one approved plan revision with all tasks closed and a required suite. Whether the pass for A arrives before or after the verified checkpoint for B, keep it in `session-history`. Keep `session-next` at `verify` and reject review and completion until the suite passes on B.
- Once all required checks pass on B, accept only a review of B. A late report for A must leave B's results and approval intact. Verify that `session-status`, `checkpoint-show` and the dashboard agree after restart.
- Use the latest verified checkpoint in the current revision to identify the source outside a correction cycle. To switch snapshots, save another verified checkpoint. Returning to A requires fresh checks and review. Cover this transition in the CLI tests and workflow examples.
- Preserve the existing rules for correction checks, conflicting base commits and sessions without a verified checkpoint. Use only reported source identifiers.

[Implementation plan](../TASKS.md) · [Session checkpoints](../WORKFLOW.md#session-checkpoints) · [Source for final checks and review](../WORKFLOW.md#source-for-final-checks-and-review) · [Review corrections](WIP-28-review-corrections.md)
