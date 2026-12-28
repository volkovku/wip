# Technology stack

These are the implementation choices for the first release of `wip`. The [architecture](ARCHITECTURE.md) defines the client and server contract. The [workflow](WORKFLOW.md) defines user-visible behavior. The [implementation plan](TASKS.md) tracks delivery.

## Build and distribution

Target Linux first. Keep platform-specific paths and service ownership isolated so macOS and Windows can follow. Build one executable from `cmd/wip` with Go 1.27 or later and `CGO_ENABLED=0`. Use `embed` for migrations, templates, CSS and JavaScript. The application works without Git. Prepare the [bundled Linux amd64 runtime](TRANSLATION.md) before the release build. Offline translation needs no network access at runtime.

Add dependencies as the code starts using them. Record the selected module versions in `go.mod` and keep `go.sum` in version control. The Go toolchain builds the application and its web assets together.

## Libraries

| Area | Choice | Use in wip |
| --- | --- | --- |
| CLI | [Cobra](https://pkg.go.dev/github.com/spf13/cobra) | Commands, required flags, help and argument validation |
| API | `net/http`, `encoding/json`, [JSON-RPC 2.0](https://www.jsonrpc.org/specification) | Authenticated local HTTP calls with typed request and result structures |
| Output | `encoding/json`, `log/slog` | Stable JSON responses on stdout and diagnostics on stderr |
| Configuration | CLI flags, [provider configuration](TRANSLATION.md#choose-a-translation-provider) and SQLite | Per-invocation options and persistent project settings |
| Dashboard protection | [Argon2id](https://pkg.go.dev/golang.org/x/crypto/argon2), `crypto/rand`, `crypto/subtle`, [Unix terminal and file operations](https://pkg.go.dev/golang.org/x/sys/unix) | Hidden password entry, private atomic verifier replacement and bounded authentication |
| User data | [adrg/xdg](https://pkg.go.dev/github.com/adrg/xdg) | Resolve `xdg.DataHome` and append `wip` for all projects |
| Identity and time | [Go `uuid`](https://pkg.go.dev/uuid), `time` | Agent-supplied project IDs, server-generated session UUIDs, UTC timestamps and RFC 3339 output |
| Storage | `database/sql`, [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) | Explicit SQL and transactions with a driver that supports builds without CGO |
| Schema | [Goose v3](https://pkg.go.dev/github.com/pressly/goose/v3), `embed.FS` | Versioned SQL migrations shipped in the binary |
| Plans | [Goldmark](https://pkg.go.dev/github.com/yuin/goldmark) | Parse Markdown into a syntax tree and validate the plan structure on import |
| Browser | `net/http`, `html/template`, [Tabler CSS 1.8.6](https://github.com/tabler/tabler) ([MIT license](../internal/server/dashboard/Tabler-LICENSE)) and vanilla JavaScript | Render pages on the server and update them through Server-Sent Events (SSE) |
| Tests | `testing`, `net/http/httptest` | Exercise commands, JSON-RPC exchanges, real SQLite files and HTTP handlers with synthetic session data |

## Process boundaries

The executable has two roles. The CLI parses commands, discovers the server and formats RPC results. The [password commands](WORKFLOW.md#dashboard-password) manage local configuration without a server. The server owns the database, state transitions and dashboard. Keep both within the [storage boundary](ARCHITECTURE.md#storage-boundary). Use typed JSON-RPC 2.0 messages over HTTP. Go's [`net/rpc/jsonrpc`](https://pkg.go.dev/net/rpc/jsonrpc) implements version 1.0.

The server sends SSE notifications after committing a transition. On notification or reconnection, the dashboard refreshes the affected view through the server. Release database transactions before waiting on a browser.

## Persistence

The server calls `store.Open(ctx)` from `internal/server/store` during exclusive startup, before announcing readiness. It owns the returned pool and closes it on shutdown. The store uses [SQLite WAL](https://www.sqlite.org/wal.html) and enables foreign keys, recursive triggers and a five-second busy timeout on each connection. Recursive triggers protect append-only events from replacement.

Goose discovers the embedded SQL files in version order and tracks applied versions in `goose_db_version`. The store requires a continuous prefix of the shipped versions starting at zero. It builds a reference schema in memory from the applied scripts and compares SQLite’s stored definitions for required tables, indexes and triggers. Extra objects are allowed. A missing or changed definition or a newer version stops startup before the store changes the journal mode.

Goose normally commits each migration separately. The store runs the pending Up scripts and Goose version writes in one SQLite transaction. A failure rolls back every schema change, data change and version write in that startup. Directory creation and WAL configuration happen outside the transaction. Write each migration as a single Up script without transaction controls.
The private `plan_translations` table stores ordered JSON text fragments and a checksum bound to the cache key. The key covers the session, numbered revision, hash of the source and requested changes, source and target languages, provider, model and translation format. Keep the model identity in sync with the release pins. Increment the format when changing how fragments are selected or assembled. Validate the complete result before saving and rebuild each response with the current template and metadata. No rendered HTML, workflow events or command records enter the cache.

- Use integer UTC microseconds for timestamps and persistent invocation and event IDs for ordering. Scope task IDs to the session. Composite foreign keys keep step and invocation links within that session.
- Use conditional SQL updates for claims and completion. Commit the successful transition and its event together. A lost race must leave progress and history unchanged.
- Keep current state in tables and history in an append-only event log. Use the event sequence for ordering. Use stable task IDs within a session independently of display order.

## Plans and evidence

Render the HTML preview and the dashboard from the same stored plan revision. Treat imported plan text and command output as untrusted template data. The browser uses embedded assets and the native `EventSource` API. The dashboard embeds `dist/css/tabler.min.css` from `@tabler/core@1.8.6` and its license. It serves the stylesheet under the same access policy as the pages. Building the executable requires no frontend toolchain.

Display supplied URLs and evidence references as inert text. Prevent Markdown images, embeds and link previews from causing external requests. Store [agent reports](WORKFLOW.md#decisions-and-evidence) in SQLite with their scope and timestamps.

For Russian translation, use Goldmark source ranges to keep code local. Use LibreTranslate by default. In Google mode, batch prose with blank lines and send it by HTTPS form POST through `net/http`. Check the returned source and segment boundaries before rendering. The Google Translate response format can change. Keep the original available on any failure.
