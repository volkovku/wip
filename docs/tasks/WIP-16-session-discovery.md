# WIP-16 — Find projects and sessions

Implement `project-list` and `session-list [--project-id <id>]` through the authenticated local server. Let a fresh agent recover a session ID using only data in SQLite.

## Acceptance criteria

- List each supplied project ID once. Return each session's UUID, project ID, state and a short issue summary. Include paused and completed sessions.
- Test an empty store, multiple projects sharing a worktree label and a project spanning several branches. Filter by the exact project ID. An unmatched filter returns an empty list.
- Verify stable ordering and equivalent text and JSON results. Listing never selects a session, writes history or contacts an issue URL.

[Implementation plan](../TASKS.md) · [Finding a session](../WORKFLOW.md#finding-a-session) · [HTTP JSON-RPC](../ARCHITECTURE.md#http-json-rpc)
