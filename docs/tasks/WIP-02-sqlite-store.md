# WIP-02 — Create the local SQLite store

Resolve the user's data directory with `adrg/xdg`. Use `database/sql` with `modernc.org/sqlite` and embedded Goose migrations for projects, checkouts, sessions, steps and events. Enforce ownership and time constraints in the schema.

## Acceptance criteria

- Test first use, reopen, upgrade and rollback on a failed migration in a temporary data directory.
- Race two CLI processes opening the same store for the first time. Verify each migration runs once, WAL is active and each new connection enforces foreign keys and a bounded busy timeout.
- Reject orphan sessions, finish times earlier than start times and closed steps without a finish time. Leave the project checkout untouched.

[Implementation plan](../TASKS.md) · [Persistence](../STACK.md#persistence) · [Local operation](../WORKFLOW.md#local-operation) · [Identity and time](../WORKFLOW.md#identity-and-time)
