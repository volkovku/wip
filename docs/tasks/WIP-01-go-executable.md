# WIP-01 — Set up the Go executable

Create the Go 1.27 module, `cmd/wip` entry point and a testable Cobra command runner. Keep CLI parsing and formatting separate from the JSON-RPC client. Document the Linux build and smoke test.

## Acceptance criteria

- Build one executable with `CGO_ENABLED=0 go build ./cmd/wip`. Confirm that `wip --help` works without a running server or a database.
- Test invalid arguments, exit codes and separation of command output from diagnostics.
- Require `--project-id` on `start-session` and `--session-id` on commands that operate on an existing session. Reject missing or blank required selectors before sending requests. Server lifecycle and discovery commands require neither ID. Allow an optional `--project-id` filter on `session-list`.

[Implementation plan](../TASKS.md) · [Build and distribution](../STACK.md#build-and-distribution) · [Session commands](../WORKFLOW.md#session-commands)
