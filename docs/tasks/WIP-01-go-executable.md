# WIP-01 — Set up the Go executable

Create the Go 1.27 module, `cmd/wip` entry point and a testable Cobra command runner. Document the Linux build and smoke test.

## Acceptance criteria

- Build one executable with `CGO_ENABLED=0 go build ./cmd/wip`. Confirm that `wip --help` works without a running server or a database.
- Test invalid arguments, exit codes and separation of command output from diagnostics.

[Implementation plan](../TASKS.md) · [Build and distribution](../STACK.md#build-and-distribution) · [Local operation](../WORKFLOW.md#local-operation)
