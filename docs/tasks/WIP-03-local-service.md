# WIP-03 — Run one service per machine

Implement `wip serve`, local client discovery, owner authentication and graceful shutdown. Acquire exclusive ownership before opening the database. Keep the ownership mechanism independent of the working directory and user data path.

## Acceptance criteria

- Race two starts from different directories. Only one succeeds. Verify recovery after a forced exit.
- Test a disconnected client, a rejected connection from another user and a browser request without credentials. Never expose the service on an external interface.

[Implementation plan](../TASKS.md) · [Local operation](../WORKFLOW.md#local-operation)
