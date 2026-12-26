# WIP-01 — Set up the Go executable

Create the Go module, `cmd/wip` entry point and a testable command runner. Document the build and smoke test.

## Acceptance criteria

- Build one executable with `go build ./cmd/wip`. Confirm that `wip --help` works without a running service or a database.
- Test invalid arguments, exit codes and separation of command output from diagnostics.

[Implementation plan](../TASKS.md) · [Local operation](../WORKFLOW.md#local-operation)
