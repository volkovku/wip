# WIP-40 — Show the active plan scope in one query

P1 · Requires [WIP-32](WIP-32-plan-drafts.md), [WIP-36](WIP-36-plan-edit.md) and [WIP-37](WIP-37-required-checks.md).

An agent resumes work while the owner is considering a narrower scope. `session-status` carries the original issue and `plan-export` defaults to the latest proposal. The agent needs the agreed scope before choosing a task or starting a review.

## Acceptance criteria

- Add `plan-show --session-id <id> [--revision <n>]` and `plan.show`. Read the goal, multiline description, ordered shared requirements with IDs and effective session check names from one revision. Include project and session IDs, revision and approval in JSON. Omit task bodies, local rules, examples and history.
- Default to the active revision used by `session-next` and `task-show`. Identify any outstanding draft by revision and approval state. Before first approval, label the current plan as pending or rejected. Report a missing plan explicitly.
- Allow an explicit revision using the same selection rules as `plan-preview`. Identify the active revision when inspecting a draft. Reject unknown revisions. Preserve the existing defaults for preview, validation and export.
- Test an issue, an approved plan and a draft with three different goals. Change a shared requirement and a session check in the draft. Verify that the default view stays on the approved scope through rejection and switches on approval. Cover discard, an empty task list, a finished session and a restart. Repeated reads over unchanged data must agree.

[Implementation plan](../TASKS.md) · [Plan revisions](../WORKFLOW.md#plan-revisions) · [Agent queries](../ARCHITECTURE.md#agent-queries) · [Required checks](../WORKFLOW.md#required-checks)
