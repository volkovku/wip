# Working on wip

`wip` (Work in progress) is a local Go application. Agents use the CLI to resume work with minimal context. People use the web interface to track progress and inspect the plan.

## Start here

- Write all project documentation in English, including this file, task descriptions, examples and command help.
- Open the task linked from [docs/TASKS.md](docs/TASKS.md). Read its acceptance criteria and the linked sections of [docs/WORKFLOW.md](docs/WORKFLOW.md) before changing behavior.
- Follow [docs/STACK.md](docs/STACK.md) when choosing libraries or build tools. Keep it current when a technology choice changes.
- Keep one file per task in `docs/tasks/`. Use the stable ID and a short descriptive suffix, as in `WIP-01-go-executable.md`. Track completion in `docs/TASKS.md` and check off a task only after verifying its acceptance criteria.
- Update the workflow and examples when behavior changes.
- Keep the implementation focused on the requested task. Preserve unrelated work in the checkout.

## Implementation rules

- Build one executable under `cmd/wip` with Go 1.27 or later. Share workflow decisions between the CLI and web interface. Keep formatting, transport and SQLite access separate from those decisions.
- Let the CLI access SQLite directly, even when the optional `wip serve` dashboard is offline. Allow at most one dashboard server per machine. Store the database and private evidence in the user's local data directory. Keep runtime files out of project checkouts.
- Use SQLite as the source of truth. Version schema changes. Write each transition and its history event in one transaction. Render previews and exports from the same plan revision.
- Scope every session to a project. Preserve `project_id`, `session_id` and task IDs across restarts, reordering and worktree changes.
- Record UTC start and finish times for every step. Only open steps may lack a finish time. Preserve failed attempts and create a new step for each retry.
- Keep `status`, `list`, `next` and `show` read-only and deterministic. Keep routine output short. Expose history and full evidence on demand. Send diagnostics to stderr and keep `--json` output machine-readable.
- Check plan approval and source freshness separately. Never close a session while required checks or review are outstanding.

## Verification

For documentation changes, check relative links, task IDs and consistency between examples and the workflow. Run `git diff --check` and inspect new files with `git status --short`.

Once the Go module exists, format changed Go files with `gofmt` and run the relevant tests followed by the repository checks.

```sh
go test ./...
go vet ./...
CGO_ENABLED=0 go build ./cmd/wip
```

Use temporary data directories and disposable Git checkouts for tests. Keep tests isolated from the user's running service and database. Exercise concurrent changes with `go test -race ./...` where supported. For interface changes, verify the affected CLI output or browser flow against the same session state.

Report what you verified and identify any checks you could not run.
