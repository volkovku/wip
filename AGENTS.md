# Working on wip

`wip` (Work in progress) is a local Go application. Agents use the CLI to resume work with minimal context. People use the web interface to track progress and inspect the plan.

## Start here

- Write all project documentation in English, including this file, task descriptions, examples and command help.
- Open the task linked from [docs/TASKS.md](docs/TASKS.md). Read its acceptance criteria and the linked sections of [docs/WORKFLOW.md](docs/WORKFLOW.md) before changing behavior.
- Follow [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for process boundaries, JSON-RPC and session identity. Use [docs/STACK.md](docs/STACK.md) for library and build choices.
- Keep one file per task in `docs/tasks/`. Use the stable ID and a short descriptive suffix, as in `WIP-01-go-executable.md`. Track completion in `docs/TASKS.md` and check off a task only after verifying its acceptance criteria.
- Update the workflow and examples when behavior changes.
- Keep the implementation focused on the requested task. Preserve unrelated work in the checkout.

## Implementation rules

- Build one executable under `cmd/wip` with Go 1.27 or later. Run one local server per machine. Only the server opens SQLite and runs migrations. Keep its database in the owner's local data directory.
- Keep the [storage boundary](docs/ARCHITECTURE.md#storage-boundary) in all application components. The running application must never fetch supplied URLs, consult Git, inspect worktrees or execute submitted commands. Render references as inert text, including in Markdown previews. Only the CLI reads files explicitly provided for import.
- Route session operations through authenticated HTTP JSON-RPC 2.0. Keep startup and discovery local. The three password commands manage only the invoking user’s dashboard configuration offline. Never start the server implicitly or fall back to direct storage access. The read-only dashboard uses the same server application logic.
- Define every standard and application-specific JSON-RPC error code as a named constant in [internal/rpc/errors.go](internal/rpc/errors.go). Use these constants in handlers, clients and tests. In Go code, use literal error codes only in the constant definitions and the independent [protocol compatibility test](internal/rpc/errors_test.go) that verifies each value.
- Put each CLI command handler, RPC method handler and HTTP route handler in its own Go file. For example, implement `server.state` in `server_state.go` and `server.stop` in `server_stop.go`. Keep registration, dispatch and shared protocol logic separate from handler implementations.
- Follow the [command naming convention](docs/WORKFLOW.md#command-names). Use `wip <resource>-<action>` in examples and agent suggestions and `<resource>.<action>` for the matching RPC method. The local password commands have no RPC methods.
- Use SQLite as the source of truth. Version schema changes. Write each transition and its history event in one transaction. Render previews and exports from the same plan revision.
- Require the agent's `--project-id` on `session-start`. Store it unchanged and generate a new `session_id`. Never infer the project from the branch or worktree. Allow `project-list` and `session-list` before selecting a session. Require `--session-id` on every command targeting an existing session. See [session identity](docs/ARCHITECTURE.md#session-identity).
- Record UTC start and finish times for every step. Only open steps may lack a finish time. Preserve failed attempts and create a new step for each retry.
- [Track every session command](docs/ARCHITECTURE.md#command-tracking), including reads, errors and retries. Keep invocation metadata separate from workflow events and exclude raw inputs and outputs.
- Keep queries read-only with respect to workflow state. Repeated queries over the same data must be deterministic. Only `session-history --commands` reads the raw invocation log through the CLI. Statistics may read compact command aggregates only. Keep routine output short. Expose history and full evidence on demand. Send diagnostics to stderr and keep `--json` output machine-readable.
- Derive progress, pending checks and review status solely from stored records. Label results as agent reports. Never claim independent verification of the source.

## Verification

Run the [full verification command](docs/tasks/WIP-65-verification.md) after preparing the offline runtime and Firefox dependencies. Set `WIP_BROWSER_PREFIX` to the Puppeteer installation prefix. Use the private directory printed by the runner to inspect each command, exit status, resource report and log.

```sh
bash scripts/verify.sh
```

For focused dashboard changes, choose regressions according to the affected behavior.

- Shared plan selectors, approval and navigation between Projects, Session and Full plan require `go test ./cmd/wip -run 'TestDashboard(PlanNavigation|Approval|ProjectsApproval)$'` and `bash scripts/test-dashboard.sh --quick --case approval`.
- Example presentation in the preview or dashboard requires `go test ./cmd/wip -run TestExamplePresentation` and full Firefox at all seven widths.
- Deletion, redirects and Activity navigation require `go test ./internal/server/dashboard -run TestDeleteSessionRollback`, `go test ./cmd/wip -run 'TestDashboard(DeleteSession|BulkDelete|Session|PlanNavigation)$'` and full Firefox for open tabs and the activity anchor.
- Live clocks and stage transitions require `go test ./cmd/wip -run TestDashboardSessionStage` and `bash scripts/test-dashboard.sh --quick --case timers`. Include full Firefox for translated plans, delivery timers and other shared layout changes.

For documentation changes, check relative links, task IDs and consistency between examples and the workflow. Run `git diff --check` and inspect new files with `git status --short`.

Once the Go module exists, format changed Go files with `gofmt` and run the relevant tests followed by the repository checks.

```sh
go test ./...
go vet ./...
CGO_ENABLED=0 go build ./cmd/wip
```

Use temporary data directories and synthetic session data for tests. Include nonexistent worktree paths and assert that supplied URLs cause no network requests. Keep tests isolated from the user's running service and database. Exercise concurrent changes with `go test -race ./...` where supported. For interface changes, verify the affected CLI output or browser flow against the same session state.

Report what you verified and identify any checks you could not run.

### Destination verification

Default to the full suite. This project permits a reduced run only under the [WIP-77 procedure](docs/tasks/WIP-77-destination-verification.md). Require explicit permission in the approved plan, any necessary user decision, a current independent clean review and all passing source evidence on equivalent inputs. Any full requirement wins. Stop on a stale review, incomplete source results or mismatched files in any checkout. Unknown or different verification inputs require the full destination suite.

Always rebuild, run isolated CLI and affected launch checks, run the focused Go and Firefox regressions and repeat source, input, status and whitespace checks. Approval changes require the questions, answers, replacement proposal and explicit approval flow. Use full coverage for shared layout, translations and every other full-browser mandate. Keep source references and fresh timings separate. Failed attempts block completion.
