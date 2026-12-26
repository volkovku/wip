# WIP-03 — Start, inspect and stop the local JSON-RPC server

Implement `server-start`, `server-state` and `server-stop` with the `servser-stop` alias. Add the authenticated HTTP JSON-RPC 2.0 endpoint and client using `net/http` and `encoding/json`. The server owns the SQLite store. Reserve the root path for WIP-09 and return 404 there.

## Acceptance criteria

- Race two starts from different working and data directories. Only one process can open SQLite. Return the same live endpoint to both callers after migrations and an authenticated readiness check.
- Check that `server-state` returns the live RPC endpoint, detects a stale discovery record and reports a stopped server without opening SQLite.
- Test valid requests, matching response IDs, invalid parameters, malformed JSON, unknown methods and authentication failures. Reject browser access to all RPC methods, including shutdown.
- Exercise both stop spellings and forced exit. Confirm that open sessions and agent steps survive shutdown and recovery.
- With the server down, verify a session command fails without starting a process or accessing the store. Test the client against `httptest` independently of the database.

[Implementation plan](../TASKS.md) · [Server lifecycle](../ARCHITECTURE.md#server-lifecycle) · [HTTP JSON-RPC](../ARCHITECTURE.md#http-json-rpc)
