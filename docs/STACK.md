# Technology stack

These are the implementation choices for the first release of `wip`. The [workflow](WORKFLOW.md) defines user-visible behavior. The [implementation plan](TASKS.md) tracks delivery.

## Build and distribution

Target Linux first. Keep platform-specific paths and service ownership isolated so macOS and Windows can follow. Build one executable from `cmd/wip` with Go 1.27 or later and `CGO_ENABLED=0`. Use `embed` for migrations, templates, CSS and JavaScript. Git operations require the system Git executable.

Add dependencies as the code starts using them. Record the selected module versions in `go.mod` and keep `go.sum` in version control. The Go toolchain builds the application and its web assets together.

## Libraries

| Area | Choice | Use in wip |
| --- | --- | --- |
| CLI | [Cobra](https://pkg.go.dev/github.com/spf13/cobra) | Subcommands, shared selectors, help and argument validation |
| Output | `encoding/json`, `log/slog` | Stable JSON responses on stdout and diagnostics on stderr |
| Configuration | CLI flags and SQLite | Per-invocation options and persistent project settings |
| User data | [adrg/xdg](https://pkg.go.dev/github.com/adrg/xdg) | Resolve `xdg.DataHome` and append `wip` for all projects |
| Identity and time | [Go `uuid`](https://pkg.go.dev/uuid), `time` | Project and session UUIDs, UTC timestamps and RFC 3339 output |
| Storage | `database/sql`, [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) | Explicit SQL and transactions with a driver that supports builds without CGO |
| Schema | [Goose v3](https://pkg.go.dev/github.com/pressly/goose/v3), `embed.FS` | Versioned SQL migrations shipped in the binary |
| Plans | [Goldmark](https://pkg.go.dev/github.com/yuin/goldmark) | Parse Markdown into a syntax tree and validate the plan structure on import |
| Browser | `net/http`, `html/template`, CSS and vanilla JavaScript | Render pages on the server and update them through Server-Sent Events (SSE) |
| Verification | System Git, `os/exec`, `crypto/sha256` | Inspect checkouts, run checks and identify the tested source |
| Tests | `testing`, `net/http/httptest` | Exercise commands, real SQLite files, temporary Git repositories and HTTP handlers |

## Process boundaries

Both entry points call the same Go packages for workflow decisions and storage. The CLI opens the user's SQLite database directly. It can start, resume and finish a session while the dashboard is offline. `wip serve` is optional and runs at most once per machine. Its exclusive ownership applies only to the web server.

The read-only dashboard watches the committed event sequence in SQLite so it can observe changes made by separate CLI processes. Send an SSE notification when the sequence advances. On notification or reconnection, refresh the affected view from current state. Keep database transactions short and release them before waiting on a browser.

## Persistence

- Use [SQLite WAL](https://www.sqlite.org/wal.html) on local storage. Enable foreign keys and a bounded busy timeout on every connection. A Go connection pool can open more than one connection.
- Serialize migrations across processes. Keep read-only commands free of implicit schema changes. Report the required upgrade when the schema is incompatible.
- Use conditional SQL updates for claims and completion. Commit the successful transition and its event together. A lost race must leave progress and history unchanged.
- Keep current state in tables and history in an append-only event log. Use the event sequence for ordering. Use stable task IDs within a session independently of display order.

## Plans and evidence

Render the HTML preview and the dashboard from the same stored plan revision. Treat imported plan text and command output as untrusted template data. The browser uses embedded assets and the native `EventSource` API. The first release needs no frontend framework or separate asset build.

Use Git to enumerate paths and read the actual source to compute the digest. Pass command arguments directly to `os/exec`. Record whether a check ran in the working tree or on an isolated snapshot. The [verification rules](WORKFLOW.md#decisions-and-evidence) define what each result establishes.
