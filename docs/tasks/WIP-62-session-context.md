# WIP-62 — Read compact session context

Use one authenticated query to resume an approved plan and inspect missing session reports before closing a testing task.

## Acceptance criteria

- Return the recommendation, selected task version and claim, source and checkpoint identity, outstanding checks and blockers from one SQLite snapshot. Preserve the active revision during drafts and retain claims on pause.
- Allow a task selector without changing the recommendation. Include review and delivery references. Bound lists and text with explicit omission indicators.
- Compare isolated CLI and RPC reads with existing queries. Verify selectors, tracking, restart stability, readable text and safe controls. Keep the full task contract and evidence available through their existing commands.
- Run `go test ./cmd/wip -run TestReleaseWorkflow` for CLI additions. The release workflow checks every command listed in `--help` against the invocation journal and verifies the restored session.
- Report a fixed `Method not found` diagnostic when an older service lacks `session.context`.

[Implementation plan](../TASKS.md) · [Session context](../WORKFLOW.md#session-context)
