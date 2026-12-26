# WIP-02 — Create the local SQLite store

Resolve the server owner's data directory with `adrg/xdg`. Use `database/sql` with `modernc.org/sqlite` and embedded Goose migrations for projects, sessions, steps and events. Key projects by the agent-supplied `project_id` and require that foreign key on each session. Store the issue, branch and worktree label as session metadata. Enforce ownership and time constraints in the schema.

## Acceptance criteria

- Test first use, reopen, upgrade and rollback on a failed migration in a temporary data directory.
- Verify that server startup applies each migration once, WAL is active and each new connection enforces foreign keys and a bounded busy timeout. Keep all storage access on the server.
- Reject orphan sessions, finish times earlier than start times and closed steps without a finish time. Leave the project checkout untouched.
- Migrate the [command log](../ARCHITECTURE.md#command-tracking) with a session foreign key and indexes for ordered session and task queries. Verify that records survive reopening the database.

[Implementation plan](../TASKS.md) · [Persistence](../STACK.md#persistence) · [Local operation](../WORKFLOW.md#local-operation) · [Identity and time](../WORKFLOW.md#identity-and-time)
