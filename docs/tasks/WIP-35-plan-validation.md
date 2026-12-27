# WIP-35 — Validate a Markdown plan before import

P1 · Requires [WIP-29](WIP-29-checklist-migration.md).

A checklist can import successfully yet leave acceptance criteria unmapped. A full suite mentioned only in task prose creates no required session check. Let the agent inspect what the server would enforce before saving a plan revision.

## Acceptance criteria

- Add `plan-validate <file> --session-id <id>` and `plan.validate`. Use the same CLI file limits, server parser and session-specific checks as `plan-import`. Only the CLI reads the supplied file. Keep embedded commands, paths and URLs inert.
- Distinguish invalid input, an importable plan with unresolved criteria and a plan ready for approval. Report the affected task or section and a way to resolve each issue. Show mapped criteria and required task and session checks. Explicitly show when the plan has no required session checks.
- Compare validation against import and preview for a first checklist, a repeated checklist, an explicit export with reordered tasks, duplicate IDs and broken dependencies. Cover an ordinary instruction to run the suite and the same command under `## Checks`. Verify text and `--json` output and document exit codes.
- Run validation twice against the same session and verify identical results. Preserve revisions, approval, task IDs, progress, activity and workflow history on success and failure. Record attempts in the command log. Revalidate at import if the session changed after validation.

[Implementation plan](../TASKS.md) · [Migrating a checklist](../WORKFLOW.md#migrating-a-checklist) · [Plan revisions](../WORKFLOW.md#plan-revisions) · [Command tracking](../ARCHITECTURE.md#command-tracking)
