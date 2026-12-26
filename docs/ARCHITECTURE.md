# wip architecture

One Go executable provides a short-lived CLI and a long-running local server. Agents send session data and progress reports over HTTP JSON-RPC. The server stores these records in SQLite. People can follow the same work in a browser.

```text
wip CLI ─── HTTP POST /rpc ──┐
                             ├── wip server ── SQLite
Browser ─── HTML and SSE ────┘
```

## Storage boundary

The CLI validates arguments, sends requests and formats responses. Only the server opens SQLite and runs migrations. It validates records, applies state transitions and answers queries using stored data. The dashboard receives notifications after database commits.

- Agents own all external work. They retrieve issues, manage source code, run checks and report outcomes.
- Treat URLs, branch names, worktree paths and evidence references as data. The CLI, server and dashboard never follow supplied URLs, preview remote content, consult Git or inspect worktrees. A missing directory or an unreachable URL has no effect on a session.
- The CLI can read a file explicitly supplied for import and send its contents. The server never opens a client-supplied path. A command in a plan or report is text and is never executed by `wip`.

## Server lifecycle

| CLI command | Behavior |
| --- | --- |
| `wip server-start` | Launch the server in the background. Wait for readiness and print its HTTP JSON-RPC endpoint. |
| `wip server-state` | Discover the server and call `server.state`. Print the state and the current endpoint when running. |
| `wip server-stop` | Call `server.stop` on the running instance and wait for shutdown. Accept `wip servser-stop` as an alias. |

1. Acquire exclusive ownership for the machine before opening SQLite. The lock must work across different working directories and data directories. A second start reports an existing instance and leaves it untouched.
2. Bind an HTTP listener on loopback, open the owner's data directory and migrate the database. Publish the endpoint in a private runtime record once ready. Confirm readiness with an authenticated `server.state` call before returning from `server-start`. Release resources if startup fails.
3. Use owner-only credentials for CLI access. Keep secrets out of endpoint URLs, logs and command output. Authenticate browser access separately and restrict it to read-only views. The browser cannot invoke administrative or mutating RPC methods.
4. On stop, acknowledge the request, reject new requests and drain active writes. Close the store, remove this instance's runtime record and release ownership. A server restart can change the endpoint. It preserves session IDs and leaves open agent steps unchanged.

Startup and discovery are local bootstrap operations. Help and argument validation also work locally. Every command that reads or changes application state requires a live server. If it is unavailable, exit nonzero with a diagnostic suggesting `wip server-start`. Never auto-start, read SQLite locally or guess a different server.

For a running instance, `wip server-state --json` returns the live address.

```json
{"state":"running","endpoint":"http://127.0.0.1:41873/rpc"}
```

With no instance, return `{"state":"stopped","endpoint":null}`. When another process holds ownership but the client cannot confirm a live authenticated instance, report `unavailable` and a null endpoint. A stale record alone cannot establish that the server is running.

## HTTP JSON-RPC

Send authenticated [JSON-RPC 2.0](https://www.jsonrpc.org/specification) calls to the discovered endpoint using HTTP `POST` and `Content-Type: application/json`. Each RPC request carries an ID and named parameters. The response echoes the request ID and contains either `result` or `error`. The request ID correlates one exchange. A `session_id` identifies persistent work across exchanges and restarts. It grants no access by itself.

| Command | Method | Required parameters |
| --- | --- | --- |
| `server-state` | `server.state` | None |
| `server-stop` or `servser-stop` | `server.stop` | None |
| `project-list` | `project.list` | None |
| `session-list` | `session.list` | None. Optional `project_id` filter |
| `start-session` | `session.start` | `project_id`, `issue`, `branch`, `working_tree` |
| `session-status` | `session.status` | `session_id` |
| Every other session operation | See the [command table](WORKFLOW.md#session-commands) | `session_id` plus operation-specific parameters |

For example, the CLI sends this request for a new session.

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "session.start",
  "params": {
    "project_id": "ader",
    "issue": {"kind": "prompt", "value": "Preserve link selection across resize"},
    "branch": "issue/link-navigation",
    "working_tree": "/src/ader-links"
  }
}
```

The server returns the identifiers after committing the session.

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "session_id": "51a935b3-1f24-4832-92e4-712ce2504917",
    "project_id": "ader"
  }
}
```

The next request needs only the new session ID to locate the work.

```json
{
  "jsonrpc": "2.0",
  "id": 2,
  "method": "session.status",
  "params": {"session_id": "51a935b3-1f24-4832-92e4-712ce2504917"}
}
```

Use the standard JSON-RPC errors for malformed requests and invalid parameters. Return a distinct application error for an unknown session. Keep transport failures distinguishable from server rejections. Never automatically retry a mutation after losing its response.

## Session identity

`wip start-session` sends all four required inputs in one `session.start` call. The CLI and server reject a missing or blank project ID before any records are created.

| Input | Interpretation |
| --- | --- |
| `--project-id` | A stable string chosen by the agent. Pass it unchanged as `params.project_id`. |
| `--issue` | Accept a prompt, an HTTP(S) URL or a file. Send a typed `issue` with `kind` and `value`. |
| `--branch` | The branch name supplied by the agent. |
| `--working-tree` | A worktree label supplied by the agent, typically a path. |

Classify `--issue` in this order and keep the original issue separate from later plan revisions.

1. An HTTP(S) URL becomes `url`. Store the exact reference without fetching, resolving or checking it at any stage.
2. An explicit file path such as `./issue.md` becomes `file`. The CLI reads the file once and sends its text as `value`. Report unreadable input before creating a session. Never probe arbitrary prompt text for a matching file.
3. Other nonempty text becomes `prompt`. Preserve it verbatim.

Find or create the project by the exact supplied `project_id`. Sessions with the same ID belong to one project across branches and worktrees. Different project IDs remain separate even when every other input matches. Preserve branch and worktree labels verbatim as session metadata.

In one transaction, store the project association, new session UUID, issue, branch, worktree label, UTC start time and initial event. Each successful start creates a distinct session, even on the same branch. The default CLI output is the bare `session_id` followed by a newline. With `--json`, print the result object.

The [discovery commands](WORKFLOW.md#finding-a-session) query collections without selecting a session. Every command targeting an existing session requires `--session-id`. Resolve task, requirement, criterion and step IDs inside that session. Reject missing, malformed and unknown selectors even when only one session exists.
