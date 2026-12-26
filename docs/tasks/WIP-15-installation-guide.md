# WIP-15 — Document and test a clean installation

Publish an English quick start, CLI and JSON-RPC examples, the plan format, data locations, server lifecycle and SQLite backup and restore instructions.

## Acceptance criteria

- Follow the guide with an empty data directory and Git unavailable. Start the server, inspect its endpoint, create a session and pass its captured ID to every subsequent session command. Approve a plan, hand off a task, submit check reports, review and finish.
- Recover the session through `project-list` and `session-list` from a fresh client. Check the command reference against CLI help and the JSON-RPC method names.
- Exercise `task-check`, `session-verify`, `task-handoff` and `session-review` with inline JSON and stdin. Reject malformed or incomplete reports before recording any event.
- Confirm the completed session is visible in the dashboard with all assets served locally. Stop the server, check the stopped state and confirm the same session ID works after restart.
- Restore the backup in isolation and compare project and session IDs, step times, plan revisions, evidence references, history and [command records](../WORKFLOW.md#retrospective-analysis) present at backup time.

[Implementation plan](../TASKS.md) · [Local operation](../WORKFLOW.md#local-operation) · [Agent workflow](../WORKFLOW.md#agent-workflow)
