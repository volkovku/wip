# WIP-39 — Validate a stored plan without a file

P1 · Requires [WIP-35](WIP-35-plan-validation.md), [WIP-36](WIP-36-plan-edit.md), [WIP-37](WIP-37-required-checks.md) and [WIP-38](WIP-38-task-examples.md).

An agent has assembled a plan one command at a time. Before asking the owner to approve it, the agent needs to see exactly which revision, criteria and checks will apply. Today `plan-validate` requires a file.

## Acceptance criteria

- Support `plan-validate --session-id <id>` and `plan.validate` with the Markdown field omitted. Inspect the latest visible proposal, falling back to the current plan when there is no draft. Read one consistent snapshot. Report a missing plan clearly. Preserve file validation, including its output, exit codes and rejection of blank input.
- Return the selected revision, approval state and approved base when applicable. Show ordered tasks, prerequisites, mapped and unmapped criteria, effective task checks and session checks in text and JSON. Distinguish readiness from recorded approval. Identify missing checks explicitly and keep plans with no required checks valid under the existing rules.
- Compare a pending and a rejected draft with the active plan. Verify the selection after discard and approval. Check an unresolved checklist, an empty task list and a plan changed between validation and approval. Preserve the existing protection against approval of a superseded revision.
- Repeat validation across a restart. Verify identical results for unchanged state and no changes to revisions, IDs, approval, progress, activity or workflow events. Track each attempt in the command log.
- Document and test a complete CLI run in an empty directory with a nonexistent worktree. Start a session, set the goal and scope, create two dependent tasks, add shared and local requirements, a criterion, two examples and checks at both scopes. Validate, preview and approve the same revision. Verify that missing reports block completion, then report passing checks, record final review and finish. Use no plan file, import or export in this run.

[Implementation plan](../TASKS.md) · [Plan revisions](../WORKFLOW.md#plan-revisions) · [Agent workflow](../WORKFLOW.md#agent-workflow) · [Command tracking](../ARCHITECTURE.md#command-tracking)
