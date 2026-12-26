# Technology stack

These are the implementation choices for the first release of `wip`. The [architecture](ARCHITECTURE.md) defines the client and server contract. The [workflow](WORKFLOW.md) defines user-visible behavior. The [implementation plan](TASKS.md) tracks delivery.

## Build and distribution

Target Linux first. Keep platform-specific paths and service ownership isolated so macOS and Windows can follow. Build one executable from `cmd/wip` with Go 1.27 or later and `CGO_ENABLED=0`. Use `embed` for migrations, templates, CSS and JavaScript. The application works without Git and without external network access.

Add dependencies as the code starts using them. Record the selected module versions in `go.mod` and keep `go.sum` in version control. The Go toolchain builds the application and its web assets together.

## Libraries

| Area | Choice | Use in wip |
| --- | --- | --- |
| CLI | [Cobra](https://pkg.go.dev/github.com/spf13/cobra) | Commands, required flags, help and argument validation |
| API | `net/http`, `encoding/json`, [JSON-RPC 2.0](https://www.jsonrpc.org/specification) | Authenticated local HTTP calls with typed request and result structures |
| Output | `encoding/json`, `log/slog` | Stable JSON responses on stdout and diagnostics on stderr |
| Configuration | CLI flags and SQLite | Per-invocation options and persistent project settings |
| User data | [adrg/xdg](https://pkg.go.dev/github.com/adrg/xdg) | Resolve `xdg.DataHome` and append `wip` for all projects |
| Identity and time | [Go `uuid`](https://pkg.go.dev/uuid), `time` | Agent-supplied project IDs, server-generated session UUIDs, UTC timestamps and RFC 3339 output |
| Storage | `database/sql`, [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) | Explicit SQL and transactions with a driver that supports builds without CGO |
| Schema | [Goose v3](https://pkg.go.dev/github.com/pressly/goose/v3), `embed.FS` | Versioned SQL migrations shipped in the binary |
| Plans | [Goldmark](https://pkg.go.dev/github.com/yuin/goldmark) | Parse Markdown into a syntax tree and validate the plan structure on import |
| Browser | `net/http`, `html/template`, CSS and vanilla JavaScript | Render pages on the server and update them through Server-Sent Events (SSE) |
| Tests | `testing`, `net/http/httptest` | Exercise commands, JSON-RPC exchanges, real SQLite files and HTTP handlers with synthetic session data |

## Process boundaries

The executable has two roles. The CLI parses commands, discovers the server and formats RPC results. The server owns the database, state transitions and dashboard. Keep both within the [storage boundary](ARCHITECTURE.md#storage-boundary). Use typed JSON-RPC 2.0 messages over HTTP. Go's [`net/rpc/jsonrpc`](https://pkg.go.dev/net/rpc/jsonrpc) implements version 1.0.

The server sends SSE notifications after committing a transition. On notification or reconnection, the dashboard refreshes the affected view through the server. Release database transactions before waiting on a browser.

## Persistence

- Use [SQLite WAL](https://www.sqlite.org/wal.html) on local storage. Enable foreign keys and a bounded busy timeout on every connection. A Go connection pool can open more than one connection.
- Run migrations once during exclusive server startup, before announcing readiness. Fail startup if the schema is incompatible. Only the server owns the SQLite connection pool.
- Use conditional SQL updates for claims and completion. Commit the successful transition and its event together. A lost race must leave progress and history unchanged.
- Keep current state in tables and history in an append-only event log. Use the event sequence for ordering. Use stable task IDs within a session independently of display order.

## Plans and evidence

Render the HTML preview and the dashboard from the same stored plan revision. Treat imported plan text and command output as untrusted template data. The browser uses embedded assets and the native `EventSource` API. The first release needs no frontend framework or separate asset build.

Display supplied URLs and evidence references as inert text. Prevent Markdown images, embeds and link previews from causing external requests. Store [agent reports](WORKFLOW.md#decisions-and-evidence) in SQLite with their scope and timestamps.
