# WIP-02 — Create the local SQLite store

Resolve the user's data directory and add versioned migrations for projects, checkouts, sessions, steps and events. Enforce ownership and time constraints in the schema.

## Acceptance criteria

- Test first use, reopen, upgrade and rollback on a failed migration in a temporary data directory.
- Reject orphan sessions, finish times earlier than start times and closed steps without a finish time. Leave the project checkout untouched.

[Implementation plan](../TASKS.md) · [Local operation](../WORKFLOW.md#local-operation) · [Identity and time](../WORKFLOW.md#identity-and-time)
