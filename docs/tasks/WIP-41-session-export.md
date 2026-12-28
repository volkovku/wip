# WIP-41 — Export a session with its plan, progress and review evidence

P1 · Requires [WIP-24](WIP-24-session-checkpoints.md), [WIP-25](WIP-25-review-source.md), [WIP-28](WIP-28-review-corrections.md) and [WIP-32](WIP-32-plan-drafts.md).

Before retiring a temporary worktree, the coordinator needs one record of the agreed plan, completed work and reviewed source. `plan-export` provides the plan definition. Progress, checkpoints and review decisions live in separate records.

## Acceptance criteria

- Add `session-export --session-id <id>` and `session.export`. Write a self-contained Markdown report to stdout by default and structured data with `--json`. Keep the existing `plan-export` format and its reimport behavior unchanged.
- Read one consistent snapshot. Include project and session IDs, branch, worktree label, session state, active plan with its revision and approval, ordered task IDs and states, recorded decisions, latest handoffs, blockers and next action. Identify any pending or rejected draft separately. Represent a missing plan or checkpoint explicitly.
- Include the latest checkpoint with its own revision, base commit, snapshot references and verified digest. Label a checkpoint from an earlier revision. Show applicable task and session check results, early and final review decisions, findings and corrections with the reported source identifiers. Distinguish earlier evidence from the results supporting completion.
- Label results as agent reports. Keep paths, commands and URLs inert. Exclude the invocation log, credentials and file contents behind references. Verify that export works with a nonexistent worktree and unavailable snapshot paths. Respect the encoded RPC response limit and fail clearly with empty stdout if the report cannot fit.
- Test a paused handoff and a finished session where review requested changes on A and approved B after a fresh suite. Compare the export with task details, checkpoint and history. Repeat after restart and check deterministic output. During a concurrent plan approval, verify that the report describes one consistent state.

[Implementation plan](../TASKS.md) · [Session checkpoints](../WORKFLOW.md#session-checkpoints) · [Review evidence](../WORKFLOW.md#source-for-final-checks-and-review) · [Storage boundary](../ARCHITECTURE.md#storage-boundary) · [RPC limits](../ARCHITECTURE.md#http-json-rpc)
