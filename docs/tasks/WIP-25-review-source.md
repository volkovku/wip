# WIP-25 — Bind final checks and review to the same source

P0 · Requires [WIP-24](WIP-24-session-checkpoints.md).

A reviewer approves snapshot A. An agent invalidates the full suite and reports a pass on B under the same plan revision. Today `session-next` recommends `session-finish` using the review of A. Require a review of B before closure.

## Acceptance criteria

- Bind the final review to the plan revision and the reported `source_revision` and `source_digest`. Show the reviewed source in the checkpoint, history and dashboard. Only submitted records can change which source is current.
- Reproduce A → invalidation → B through the CLI. Require `verify` while a required check is missing, invalidated or for another snapshot. After all checks pass on B, require `review` and reject `session-finish` until B is approved.
- Reject a stale review of A after B becomes current. Test mixed check digests, a report with a conflicting base and the same digest, and a plan without required session checks. Preserve earlier evidence and verify the same decision after restart.
- Cover sessions created before source tracking. Keep completed sessions readable. Document how to supply missing source identifiers for active work. A report without a source cannot establish a match to a known snapshot.

[Implementation plan](../TASKS.md) · [Report input](../WORKFLOW.md#report-input) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence) · [Session completion](../ARCHITECTURE.md#notes-and-session-completion)
