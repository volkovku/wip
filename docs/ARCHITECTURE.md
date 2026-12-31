# wip architecture

One Go executable provides a short-lived CLI and a long-running local server. Agents send session data and progress reports over HTTP JSON-RPC. The server stores these records in SQLite. People can follow the same work in a browser.

```text
wip CLI ─── HTTP POST /rpc ──┐
                             ├── wip server ── SQLite
Browser ─── HTML and SSE ────┘
```

## Storage boundary

The CLI validates arguments, sends requests and formats responses. Only the server opens SQLite and runs migrations. It validates records, applies state transitions and answers queries using stored data. The dashboard receives notifications after database commits.

The [dashboard password commands](WORKFLOW.md#dashboard-password) manage one local configuration file offline. They skip service discovery, RPC, SQLite and session tracking.

- Agents retrieve issues, manage source code, run checks and report outcomes. The dashboard runs [LibreTranslate](TRANSLATION.md) locally unless the owner has selected Google and a reader explicitly requests a Russian translation.
- Treat URLs, branch names, worktree paths and evidence references as data. The CLI, server and dashboard never follow supplied URLs, preview remote content, consult Git or inspect worktrees. A missing directory or an unreachable URL has no effect on a session.
- The CLI can read a file explicitly supplied for import and send its contents. The server never opens a client-supplied path. A command in a plan or report is text and is never executed by `wip`.

## Server lifecycle

| CLI command | Behavior |
| --- | --- |
| `wip server-start` | Launch the server in the background. Wait for readiness and print its HTTP JSON-RPC endpoint. |
| `wip server-state` | Discover the server and call `server.state`. Print the state and the current endpoint when running. |
| `wip server-stop` | Call `server.stop` on the running instance and wait for shutdown. |

1. The Linux child acquires an abstract Unix socket shared by users in the machine network namespace. The kernel releases it on process death. The socket is independent of working and data directories. A competing start waits for authenticated readiness and returns the existing URL.
2. Bind a loopback listener, open the owner’s data directory and migrate the database. The launching CLI receives the endpoint and credential over a private startup channel. It verifies `server.state` before the child publishes `wip/server.json` atomically under `$XDG_RUNTIME_DIR` or `/run/user/<uid>`. A failed handshake releases ownership.
3. The live owner supplies a fingerprint of the private record. The CLI verifies the owner and fingerprint before sending a signed request. Keep credentials out of endpoint URLs, logs and output. Reject browser requests at the RPC boundary. The root path redirects to the [dashboard](tasks/WIP-09-web-dashboard.md) under `/dashboard/` on the same origin.
4. On stop, acknowledge the request, end dashboard streams, reject new requests and drain active writes. Close the store, remove this instance’s runtime record and release ownership. The CLI waits for the original process using a Linux pidfd when available. On older kernels or when access is restricted, it checks the socket peer before reading any announcement. A server restart can change the endpoint. It preserves session IDs and leaves open agent steps unchanged.

Startup and discovery are local bootstrap operations. Help and argument validation also work locally. Every command that reads or changes application state requires a live server. If it is unavailable, exit nonzero with a diagnostic suggesting `wip server-start`. Never auto-start, read SQLite locally or guess a different server.

For a running instance, `wip server-state --json` returns the live address.

```json
{"state":"running","endpoint":"http://127.0.0.1:41873/rpc"}
```

With no instance, return `{"state":"stopped","endpoint":null}`. When another process holds ownership but the client cannot confirm a live authenticated instance, report `unavailable` and a null endpoint. A stale record alone cannot establish that the server is running.

## Browser access

The server reads the [optional dashboard password](../README.md#follow-work-in-the-browser) once at startup. HTTP Basic protects all dashboard routes when configured. The signed RPC endpoint has independent credentials. Browser requests require the exact listener host and port. Reject foreign origins and embedding. Serve escaped text, embedded assets and uncached responses.

The CLI writes only a single PHC record `$argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>`. Each set uses a fresh 16-byte random salt and a 32-byte result, both in canonical unpadded Base64. The CLI atomically replaces the verifier with a private sibling file at mode 0600. It creates the owner-controlled `wip` directory at mode 0700 when needed. Startup and status validate the record without rewriting it.

The dashboard limits concurrent Argon2id checks to two per server. Waiting requests honor cancellation. Compare hashes in constant time and release capacity before rendering or streaming.

The session overview at `/dashboard/session/{id}` reads progress, reports and task details, including each task’s steps. The Activity page at `/dashboard/session/{id}/activity` reads session context, task filter choices and the selected activity from one snapshot. Valid history queries on the overview redirect to Activity with the original query. The browser retains the fragment. Both routes use the same dashboard access checks.

The index follows all sessions. Each session page subscribes to `/dashboard/events?session=<uuid>` and refreshes on connection, reconnection and each committed change to that session. An index stream omits the selector. Notifications carry no session content. A slow stream can coalesce updates. The database snapshot ends before rendering or waiting on the network. The dashboard reads stored records directly through the server and skips invocation tracking.

A [question round](WORKFLOW.md#ask-questions-before-approval) accepts a same-origin JSON POST to `/dashboard/session/<uuid>/plan/answers?revision=<n>` with `X-Wip-Answers` set to the displayed decision digest. The body contains only `answers`, an array with one `question_id` and either `option_id` or `text` per question. Limit the entire body to 64 KiB, including streamed requests. Reject malformed or incomplete data with 400, invalid access with 403, stale or already answered revisions with 409 and excess bytes with 413. Return 204 after commit and notify subscribers.

Approval requires a same-origin empty POST to `/dashboard/session/<uuid>/plan/approve?revision=<n>` with `X-Wip-Approve` set to the displayed decision digest. Approval binds to the stored original independently of the translation provider. The server verifies that the proposal is current and pending under the writer lock. It invokes the same validation, draft activation and history transition as `plan-approve`, with actor `dashboard`. A stale page or duplicate returns HTTP 409.

Projects uses the same approval endpoint for each eligible selected session. The index reads the latest proposal and session clock in one snapshot. The overview reads the same stage and work intervals. The browser updates elapsed time locally and clears selections for hidden, removed or changed proposals.

Session deletion uses a confirmation page under `/dashboard/session/<uuid>/delete`. GET only renders a preview. An explicit same-origin form POST includes the UUID, latest event and invocation IDs and running invocation count. Under the writer lock the store compares these with current values. A mismatch returns HTTP 409 with a new confirmation. On success a single SQLite statement deletes the session and its cached translations and triggers cleanup of dependent rows and the last empty project. Events remain append-only while their session exists. Notifications follow commit.

Projects posts the selected session UUIDs to `/dashboard/delete` for one preview. A second same-origin POST submits the same list and one confirmation digest over all session deletion evidence. The server validates every session under the writer lock and commits all deletions together. A changed or missing session returns HTTP 409, and a missing session requires a fresh selection.

The [language control](WORKFLOW.md#read-a-plan-in-russian) posts to the displayed plan’s numbered URL with the exact local origin, `X-Wip-Translate: ru`, a decision digest in `X-Wip-Decision` and an empty body. The digest covers the provider, session, revision, active revision, approval, reason and presence of answers. Translate question prompts and labels with the plan. Keep submitted answers out of provider requests. A changed decision or provider returns HTTP 409 before translation. The server reads [provider configuration](TRANSLATION.md#choose-a-translation-provider) at startup. LibreTranslate runs offline. Only in Google mode does the server send prose to the fixed HTTPS endpoint in a fresh form request without dashboard credentials, session metadata or browser headers. It rejects redirects and renders the complete result through the escaped plan template. A second decision check prevents stale replies from replacing updated feedback. No workflow event or invocation is recorded.

The server shares each operation among readers of the same input. It cancels the worker when the final reader leaves. Cache hits do not occupy either of the two provider slots. No database transaction spans provider work. Google requests use up to 64 sequential batches of 4,000 UTF-8 bytes before form encoding. Each Google batch allows 12 seconds and a 1 MiB response. Both providers allow 45 seconds overall and 8 MiB of translated text in total. Cancellation or shutdown ends pending requests. Missing or incomplete translations fail as a unit. The browser never retries automatically.

## HTTP JSON-RPC

Send authenticated [JSON-RPC 2.0](https://www.jsonrpc.org/specification) calls to the discovered endpoint using HTTP `POST /rpc` and `Content-Type: application/json`. The CLI signs each request body with HMAC-SHA256 using the private credential. Each request carries a string or numeric ID and named parameters. The response echoes the request ID and contains either `result` or `error`. The request ID correlates one exchange. A `session_id` identifies persistent work across exchanges and restarts. It grants no access by itself.

Use the [canonical command name](WORKFLOW.md#command-names) in help, examples and suggested actions. The CLI accepts `start-session` as an alias for `session-start` and `servser-stop` as an alias for `server-stop`. Resolve aliases before validating arguments and dispatching to the same RPC method.

| Command | Method | Required parameters |
| --- | --- | --- |
| `server-state` | `server.state` | Empty object `{}` |
| `server-stop` | `server.stop` | Empty object `{}` |
| `project-list` | `project.list` | None |
| `session-list` | `session.list` | None. Optional `project_id` filter |
| `session-start` | `session.start` | `project_id`, `issue`, `branch`, `working_tree` |
| `session-status` | `session.status` | `session_id` |
| `session-stats` | `session.stats` | `session_id`, optional positive integer `page` and stage key `stage` |
| `session-export` | `session.export` | `session_id` |
| `session-context` | `session.context` | `session_id`, optional positive integer `task_id`, optional `view` (`task`, `verify`, `review` or `delivery`) |
| `session-next` | `session.next` | `session_id` |
| `session-verify` | `session.verify` | `session_id`, `report` |
| `check-batch` | `check.batch` | `session_id`, `report`, optional pair `task_id` and `if_version` |
| `checkpoint-patch` | `checkpoint.patch` | `session_id`, `report` |
| `checkpoint-set` | `checkpoint.set` | `session_id`, `report` |
| `checkpoint-show` | `checkpoint.show` | `session_id` |
| `task-list` | `task.list` | `session_id` |
| `task-show` | `task.show` | `session_id`, positive integer `task_id` |
| `plan-import` | `plan.import` | `session_id`, `markdown` |
| `plan-edit` | `plan.edit` | `session_id` and at least one of `goal` or `description` |
| `plan-validate` | `plan.validate` | `session_id`, `markdown` (optional) |
| `plan-draft` | `plan.draft` | `session_id` |
| `plan-discard` | `plan.discard` | `session_id`, integer `revision`, optional `actor` |
| `plan-export` | `plan.export` | `session_id`, optional integer `revision` |
| `plan-preview` | `plan.preview` | `session_id`, optional integer `revision` |
| `plan-show` | `plan.show` | `session_id`, optional integer `revision` |
| `plan-approve` | `plan.approve` | `session_id`, integer `revision`, optional `actor` |
| `plan-wait` | `plan.wait` | `session_id`, positive integer `revision`, optional `answers: true` |
| `plan-reject` | `plan.reject` | `session_id`, integer `revision`, `reason`, optional `actor` |
| `task-start` | `task.start` | `session_id`, integer `task_id`, optional `actor` and `if_version` |
| `task-done` | `task.done` | `session_id`, integer `task_id`, optional `actor` and `if_version` |
| `task-reopen` | `task.reopen` | `session_id`, integer `task_id`, `reason`, optional `actor` and `if_version` |
| `task-review` | `task.review` | `session_id`, integer `task_id`, `report` |
| `correction-add` | `correction.add` | `session_id`, `report` |
| `correction-check` | `correction.check` | `session_id`, `report` |
| `task-block` | `task.block` | `session_id`, integer `task_id`, `reason`, optional `actor` and `if_version` |
| `task-unblock` | `task.unblock` | `session_id`, integer `task_id`, optional `actor` and `if_version` |
| `task-handoff` | `task.handoff` | `session_id`, integer `task_id`, `report`, optional `if_version` |
| `task-check` | `task.check` | `session_id`, integer `task_id`, `report`, optional `if_version` |
| `session-history` | `session.history` | `session_id`, optional integer `task_id` and boolean `commands` |
| `step-start` | `step.start` | `session_id`, `name`, optional integer `task_id`, integer `delivery_task` or `review_task` with `actor`, or integer `testing_task` with `actor: "tdd"` |
| `step-finish` | `step.finish` | `session_id`, integer `step_id`, `outcome` |
| `comment-add` | `comment.add` | `session_id`, `text`, optional integer `task_id` and `actor` |
| `decision-add` | `decision.add` | `session_id`, `text`, optional integer `task_id`, `actor` and `reason` |
| `session-pause` | `session.pause` | `session_id`, optional `actor` and `reason` |
| `session-resume` | `session.resume` | `session_id`, optional `actor` |
| `session-review` | `session.review` | `session_id`, `report` with optional `delivery` label |
| `session-finish` | `session.finish` | `session_id` |
| `task-add` | `task.add` | `session_id`, `summary`, optional `details`. For a plan task, optional integer `requires`. For a review task, `review_task: true` and optional integer pair `review_id`, `finding`. For repeat testing use only `session_id`, `testing_task: true` and integer `review_id` |
| `task-edit` | `task.edit` | `session_id`, `task_id`, at least one of `summary` and `details` |
| `task-delete` | `task.delete` | `session_id`, `task_id` |
| `task-move` | `task.move` | `session_id`, `task_id`, one-based `position` |
| `check-add` | `check.add` | `session_id`, `name`, optional integer `task_id` |
| `check-edit` | `check.edit` | `session_id`, `name`, `new_name`, optional integer `task_id` |
| `check-delete` | `check.delete` | `session_id`, `name`, optional integer `task_id` |
| `check-list` | `check.list` | `session_id`, optional integer `task_id` |
| `dependency-add` | `dependency.add` | `session_id`, `task_id`, `requires` |
| `dependency-remove` | `dependency.remove` | `session_id`, `task_id`, `requires` |
| `dependency-list` | `dependency.list` | `session_id`, `task_id` |
| `requirement-add` | `requirement.add` | `session_id`, `text`, optional `task_id` |
| `requirement-edit` | `requirement.edit` | `session_id`, `requirement_id`, `text` |
| `requirement-delete` | `requirement.delete` | `session_id`, `requirement_id` |
| `requirement-list` | `requirement.list` | `session_id`, optional `task_id` |
| `criterion-add` | `criterion.add` | `session_id`, `task_id`, `text` |
| `criterion-map` | `criterion.map` | `session_id`, integer `item`, integer `task_id`, integer `revision` |
| `criterion-edit` | `criterion.edit` | `session_id`, `criterion_id`, `text` |
| `criterion-delete` | `criterion.delete` | `session_id`, `criterion_id` |
| `criterion-list` | `criterion.list` | `session_id`, `task_id` |
| `example-add` | `example.add` | `session_id`, `task_id`, `text` |
| `example-edit` | `example.edit` | `session_id`, `example_id`, `text` |
| `example-delete` | `example.delete` | `session_id`, `example_id` |
| `usage-add` | `usage.add` | `session_id`, bounded usage `report` |
| `usage-summary` | `usage.summary` | `session_id` |
| `usage-list` | `usage.list` | `session_id`, optional `offset`, `limit`, `group` or exact `worker_id` and `sample_id` |
| `example-list` | `example.list` | `session_id`, `task_id` |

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

Requests and responses allow up to 8 MiB per encoded body, including the envelope. The server checks the encoded mutation result, echoed ID and newline before commit. Oversized bodies return HTTP 413. Only successful `session.status` replies allow an extra 49 bytes for `last_activity_at`, up to 8192 encoded bytes for `workflow` and up to 88 bytes for `work`, including each comma and key. The server and client subtract only the actual encoded size of `work` when present. The server and client check the metadata and workflow allowances separately. Session creation checks the expanded status against that limit. The discovery record retains its separate 4 KiB limit.

Use the standard JSON-RPC errors for malformed requests and invalid parameters. Reject invalid parameters with -32602 and an unknown session with -32001. Keep transport failures distinguishable from server rejections. Never automatically retry a mutation after losing its response.

## Session identity

`wip session-start` sends all four required inputs in one `session.start` call. The CLI and server reject a missing or blank project ID before any records are created.

| Input | Interpretation |
| --- | --- |
| `--project-id` | A stable string chosen by the agent. Pass it unchanged as `params.project_id`. |
| `--issue` | Accept a prompt, an HTTP(S) URL or a file. Send a typed `issue` with `kind` and `value`. |
| `--branch` | The branch name supplied by the agent. |
| `--working-tree` | A worktree label supplied by the agent, typically a path. |

Classify `--issue` in this order and keep the original issue separate from later plan revisions.

1. An HTTP(S) URL becomes `url`. Recognize the scheme case-insensitively and store the exact reference without network access.
2. An explicit path starting with `./`, `../` or `/` becomes `file`. The CLI opens a regular file once and sends its text as `value`, preserving line endings and trailing whitespace. Report unreadable input before creating a session. Never probe arbitrary prompt text for a matching file.
3. Other nonempty text becomes `prompt`. Preserve it verbatim.

The CLI and server require nonblank UTF-8 issue values of at most 1 MiB (1,048,576 bytes). The CLI reads at most one byte beyond this limit to detect oversize files. The server validates the decoded value and treats file contents as text.

Find or create the project by the exact supplied `project_id`. Sessions with the same ID belong to one project across branches and worktrees. Different project IDs remain separate even when every other input matches. Preserve branch and worktree labels verbatim as session metadata.

In one transaction, store the project association, new session UUID, issue, branch, worktree label, UTC start time, initial event and first command invocation. Each successful start creates a distinct session, even on the same branch. The default CLI output is the bare `session_id` followed by a newline. With `--json`, print the result object.

The `session.status` result contains `session_id`, `project_id`, `goal`, `state`, `branch`, `working_tree`, `started_at`, `last_activity_at`, nullable `finished_at`, the complete typed `issue` and a `workflow` summary. The server derives state from the finish time and pause record and reports UTC timestamps in RFC 3339. Equivalent UUID spellings select the same canonical ID.

The [discovery commands](WORKFLOW.md#finding-a-session) query collections without selecting a session. Every command targeting an existing session requires `--session-id`. Resolve task, requirement, criterion, example and step IDs inside that session. Reject missing, malformed and unknown selectors even when only one session exists.

## Plan revisions

The CLI reads the explicitly named regular file and sends its UTF-8 text alone with the session selector. The server checks the decoded 1 MiB limit and parses top-level headings and lists with Goldmark. See [plan revisions](WORKFLOW.md#plan-revisions) for the format and legacy conversion.

An immediate SQLite transaction allocates the next revision, stores the ordered definition and checks retired IDs and unfinished task steps. The transaction updates activity and records one successful `plan-import` invocation linked to a `plan-imported` event with the revision. The session issue remains the source for status.

Schema 17 links each proposal to its approved base in `plan_drafts`. It keeps existing revisions and their task states intact. Before the first approval, edits and imports update the initial plan directly. Revision-scoped dependency edges can reference proposed tasks before activation. Graph validation checks endpoints against the saved definition. A `plan-drafted` event records an explicit copy. Later edits and imports inherit the base. The server reads the latest visible revision for plan views and its base for workflow operations. A `plan-discarded` event excludes that draft and its intermediate versions from default selection. Numbered views and history remain available.

The existing definition JSON stores ordered questions. The approval transaction rejects any revision containing questions with -32053. The answer transaction checks the latest pending revision, the digest and absence of a previous submission under the same writer lock. It binds IDs to original labels and writes one append-only `plan-answered` event with the ordered answer set in the existing text column. Its `plan-answers` invocation carries metadata only. History exposes the structured `answers` field. The submission leaves approval and task progress intact.

Approval applies the saved definition in one transaction. The server checks live steps again, reserves removed IDs, adds new tasks and compares obligations with the base. It reopens only closed tasks with changed requirements, criteria or named checks. Rejection preserves the draft and feedback. Neither rejection nor discard changes active task records. Competing approval and discard requests serialize under the writer lock.

`plan.show` reads the [active scope](WORKFLOW.md#plan-revisions) and outstanding draft metadata in one SQLite transaction. A numbered request uses the same revision selector as preview. The server decodes the goal, description and shared sections from the selected definition and applies the same check normalization as validation. The draft summary contains only the revision and approval state. The query records an invocation and leaves workflow events intact.

With `markdown` omitted, `plan.validate` reads the latest visible revision, its decision and dependencies in one transaction. For a draft without questions, the same transaction checks whether a removed task has an unfinished step and returns -32010 if it does. Explicit null and blank values are invalid. The result adds `revision`, `approval`, the draft base as `active_revision` when applicable and prerequisite IDs as `requires` on dependent tasks.

For a stored plan with unresolved criteria, `plan.validate` retains `unmapped` and returns `unmapped_items` in source order. Each entry has a one-based `item` and `text`. The server reads legacy text fences and uses Markdown list boundaries to preserve heading context and literal examples. It bounds repeated heading expansion before constructing the response.

With `markdown` supplied, `plan.validate` runs the same import checks in a transaction that rolls back before the dispatcher completes the invocation. The result contains the session and project identifiers, status, task criteria and normalized check names. Unmapped criteria include a diagnostic. Invalid candidates use the corresponding import error code. A later import evaluates the candidate again against the current session.

`plan.edit` writes the goal and its body to the existing plan definition. A first edit requires a goal. The server checks the Markdown round trip before committing the revision, activity and `plan-edited` event with the successful invocation. The result includes the pending revision and its approved base when drafting.

Each [individual edit](WORKFLOW.md#task-editing-and-dependencies) creates a pending revision under the same writer lock. The server allocates IDs inside the session, preserves previous revisions and copies the dependency graph forward with any requested change. A Markdown round trip preserves prerequisite IDs across reordering. Validate the graph before accepting a new revision. A new task can initialize the plan from the session issue. Task order and stable IDs are independent.

`criterion.map` checks the latest visible revision under the writer lock before resolving the numbered item. It allocates a fresh criterion ID, removes the selected item and commits the new pending revision with a `criterion-mapped` event. A stale revision returns -32015. A missing item returns -32052. Approval remains blocked while unresolved items remain.

With `requires`, `task.add` checks the prerequisite against the selected proposal and inserts the edge alongside the new task in the transaction that records `task-added`. The result includes `requires`. A self-reference returns -32031. A missing task returns -32002.

An invalid position returns -32030. Dependency errors use -32031 for invalid endpoints, -32032 for a duplicate, -32033 for a cycle, -32034 for deleting a linked task and -32035 for a missing edge. Missing requirements and criteria return -32036 and -32037 respectively.

[Required check edits](WORKFLOW.md#required-checks) write a pending revision and a `check-added`, `check-edited` or `check-deleted` event in the same transaction. A duplicate check returns -32038. A missing check returns -32039. The editor parses the resulting Markdown to verify the check names and their order. A session check affects the detail size of every task. A task check definition affects only that task. The read-only `check.list` returns the normalized names from the latest visible proposal.

The revision stores each task’s ordered examples in its Examples section. A legacy section body represents one example. The editor reserves example IDs across all saved revisions, including discarded drafts. The latest plan supplies the list and the active plan supplies task details. The server records `example-added`, `example-edited` and `example-deleted` with the task and revision in the same transaction. An unknown example ID returns -32044.

Imports, decisions and views include canonical `session_id`, unchanged `project_id`, numeric `revision` and `approval`. Imports return `pending`. Decisions and views report the selected revision's state. Export adds `markdown` and preview adds `html`. Both render the same stored definition. The template escapes supplied text and embeds styling. Before committing an import or decision the server checks both encoded views with a CLI UUID, envelope and newline against the 8 MiB limit.

Decision writes check the latest visible revision of an open session in the same immediate transaction as the event and invocation. Each `plan-approved`, `plan-rejected` or `plan-discarded` event stores the revision, actor and UTC microsecond timestamp. Rejection stores its reason in the event. Views read the definition and latest decision in one query ordered by event ID. The preview includes current feedback as text. Export carries the state in its comment. Draft results include `active_revision`. A superseded revision returns -32015 and directs the caller to preview the latest revision.

Authenticated `plan.wait` subscribes to post-commit notifications for its session before reading the selected and current plans. Each wakeup rereads SQLite and releases its transaction before waiting. A pending wait has no RPC write deadline. Cancellation or server shutdown removes its subscription. A completed result contains `session_id`, `revision`, `decision` and a `reason` on rejection. The decision can be `approved`, `rejected`, `discarded` or `superseded`. An approved base remains active until a different revision replaces it. Removing a session wakes its waiters with the session-not-found error.

With `answers: true`, a stored submission takes precedence over later revision changes. Return `decision: answered` with the original ordered answers. A pending question-free plan cannot satisfy this mode. The normal approval wait returns an unsuccessful CLI result on an answered round, with no answer text.


Plan errors use -32006 for invalid Markdown, -32007 for no plan, -32008 for a missing revision, -32009 for duplicate IDs, -32010 for active task removal, -32011 for a retired ID, -32012 for a repeated legacy import, -32013 for oversized views and -32014 for a legacy ID conflicting with an existing task. Unknown sessions use -32001 and finished sessions reject imports with -32005.

## Reported usage

Schema 021 stores [usage reports](WORKFLOW.md#reported-usage) in `usage_samples`. A unique session, worker and sample key identifies a request or coverage gap. An append-only ordinal bounds each session at one million rows. A session deletion cascades to its reports.

The dispatcher tracks each attempt. An immediate transaction compares normalized content, checks the active plan and any step scope, and finalizes a successful invocation with the insert or exact replay. The server checks response size before committing. A conflict returns -32070, a full session returns -32071 and a missing exact lookup returns -32072. The transaction never advances workflow state. A committed report can refresh Session.

The summary and list use one read-only SQLite snapshot each. Session and Statistics each read optional usage from their existing transaction. Statistics uses the same observation instant for all work intervals and excludes its own invocation and later calls from the command summary. The query bounds each group list and selects the five largest known uncached requests. Only invocation metadata enters the command log. The workflow history, exports and compact handoffs exclude usage reports.

## Agent queries

Status and next use read-only transactions. With the configured SQLite driver, the first read establishes the snapshot without reserving the writer lock. The dispatcher records the start and finish of each invocation separately. See the [concurrent snapshot regression](tasks/WIP-76-query-snapshot.md).

The four [agent queries](WORKFLOW.md#agent-workflow) use one SQLite snapshot each. The server reads current membership and order from the active plan and joins task states and live claims by session and task ID. Status and next include the outstanding `draft` when present. A pause overrides plan decisions. A finish record takes precedence over a pause. A block or an incomplete prerequisite excludes a task from selection without releasing its claim. The server counts each blocked task once.

The [session context views](WORKFLOW.md#session-context) extend the compact result only when requested. The server projects the active definition, workflow recommendation and current reports inside the same read transaction. The task view uses the selected definition and revision-scoped dependencies. The verify view uses applicable reports and preserves the first position of a repeated name. Review and delivery use the stored decision, marker and attempt identities. The extra encoded JSON includes its key and omission metadata in the 16 KiB limit. Full evidence remains available through the existing queries.

The CLI sends `Wip-Named-Steps: 1` for `session.context` independently of work timing. Without the header the server preserves the original verify fields and check budget. An approved verify view on a capable server adds `named_steps`. A missing section signals an older response. The client validates both lists, unique positive IDs, nullable task scope, open order, states, outcomes and omission metadata.

Within the same read transaction the server joins session steps to `step-started` events without actors and excludes starts paired with `task-started` in the same invocation. Review and delivery starts carry actors. Report steps have no start event. Finish event IDs order completed entries. The query counts both populations and bounds candidates per list by dividing the wire budget by the smallest encoded open entry. The server fits whole open entries first, then session and task checks, then recent finishes. It includes separate omission counts and a history query for missing attempts. The projection uses workflow events and step records. The invocation log remains available through retrospective queries.

Schema 9 stores handoffs ordered by persistent ID. Schema 10 adds session pauses, task blocks and revision-scoped dependencies. Schema 11 links each new handoff event to its report. Earlier reports retain their original ordering without synthetic events. Details read only the applicable sections and the newest handoff for that task. Missing plans return -32007 for list and show. Missing and retired tasks return -32002.

Status reasons, task summary excerpts in recommendations and rejection or pause excerpts use up to 1024 UTF-8 bytes before an ellipsis. Full task summaries remain available in JSON. When all remaining tasks are blocked, the reason lists up to three tasks with up to four unmet prerequisite IDs per task and a count of additional entries. Each manual reason in that list uses up to 160 UTF-8 bytes before an ellipsis. Task details include the full task-specific reasons and prerequisites within the response limit.

The [session export](WORKFLOW.md#session-export) uses one read transaction for the active plan, workflow, next action, latest checkpoint, handoffs and selected history. It preserves the event IDs that link findings and corrections. It uses the task and session check selection rules to mark current results. The server tracks the query separately from the report. The regular 8 MiB limit includes the encoded result, echoed ID and envelope. The CLI renders Markdown locally after receiving the complete result.

## Task claims and step transitions

A `task.start` transaction checks the active revision's approval, membership in its definition and the task's open state. Missing approval returns -32016. A competing claim returns -32017. The server opens an `implementation` step and writes one invocation linked to `task-started` and `step-started` events in that order. Both events carry the actor and approved revision. The paired events identify the step holding the claim until it finishes. Ordinary step names have no effect on claims.

The server reads the task version in the same snapshot as its details. The latest event ID for that task or a plan import, edit or decision in that session supplies the version. Each task progress write checks optional `if_version` inside the immediate transaction. A mismatch returns -32018. A pause, manual block or unmet prerequisite prevents a claim or completion and returns -32019. A duplicate manual block returns -32020 and an absent manual block returns -32021. Conflicts include a canonical task reload command.

In the same transaction, `task.start` and `task.done` check the latest early review for each preceding task in the approved definition. Only reviews for the current revision and latest task attempt apply. The first pending review returns -32019 with the review event and task ID. A request for changes remains pending until a reviewer approves the replacement request. Rejections appear in the invocation log and preserve claims, steps and workflow history.

A `task.done` transaction repeats the approval, membership, version and eligibility checks. It evaluates the current task's criteria and named checks in plan order. Pending evidence returns -32023 with the first unmet item, its state and a reload command. An invalid or foreign `criterion_id` returns -32602.

An explicit `task.reopen` changes a completed task back to open under its existing ID. It records a reason without changing the plan revision. The reopen event separates attempts. Task checks preceding it remain in history. Closure requires fresh evidence for that task. Session verification and final approval must also follow the reopen.

The server conditionally closes the open task. For a live claim it finishes the paired step as `succeeded` with `finish_observed=false` and appends `step-finished` before `task-completed`. Both events use the completion actor, approved revision, invocation and timestamp. Only the step event and invocation link to the step. An unclaimed task records just `task-completed`. The completion event ID supplies the new task version in either case. The transaction commits the final invocation and activity together with those changes. The dispatcher sends one refresh after commit.

The server checks the resulting task details against the encoded limit with a CLI UUID before committing claims, blocks, handoffs, task check reports or individual plan edits. A shared requirement or session check edit checks every current task. A task-specific edit checks its affected task, and a deletion skips the removed task. It reserves space for the longest approval, a 19-digit event ID, a 19-digit work total and a UTC live anchor with six fractional digits. Oversized details return -32022. A block creates a `task-blocked` event carrying its reason. Clearing it records `task-unblocked`. A `task-handoff` event identifies the exact report through its handoff ID. Each event supplies the resulting version.

The server validates named parameters and resolves the canonical session UUID. A task step requires an existing open task in that session. The server derives task scope from the stored step on finish. A conditional update closes only an open step. Both operations reject finished sessions.

An immediate SQLite transaction serializes competing writes. Each successful transition advances `last_activity_at` to the later of its previous value and the transition time. The server records a successful invocation and links it to the events at that instant. An error rolls back all changes. The activity migration backfills the latest session, step or event timestamp. Older step references survive without creating tasks.

Step errors use -32002 for a missing task, -32003 for a missing step, -32004 for an already finished step and -32005 for a closed scope. IDs outside the selected session report missing. Storage failures use -32603. See [steps and notes](WORKFLOW.md#steps-and-notes) for the result fields.

## Agent check reports

Schema 12 links each report to one `task-check` or `session-verify` event. The server stores the full [report](WORKFLOW.md#report-input) with the original name and a whitespace-normalized key. The server selects the latest event ID per session, revision, task and normalized name for ordinary checks. Criterion reports carry the optional `criterion_id` in the same JSON column and use that ID in place of the name. The existing index covers session, revision, task, name key and descending event ID. A null task ID selects the session scope. Report times describe the check. The event records the server time.

Schema 22 binds a session and hashed submission key to the hash of the validated batch parameters and the compact result. The binding includes scope, original version, ordered reports and source. Transport IDs are excluded. The immediate transaction checks replay before mutable workflow state, then validates and writes each report using the existing event kinds. A fresh batch links all events to one invocation. A replay records a separate call without appending workflow events or publishing an update. Session deletion cascades to the bindings. See [batch check reports](WORKFLOW.md#batch-check-reports).

In one immediate transaction the server checks the current revision, open scope and optional task version. It saves the report, any finished step and the event, advances activity and finalizes the invocation. Invalidation requires the latest result in the same scope to be a pass or failure. Missing results and repeated invalidations return -32602. A revision mismatch returns -32015. A task report's event ID supplies its new version. Only a committed change triggers a dashboard refresh.

Status and next evaluate all applicable session results before shortening the status response. Task details, dashboard summaries and the completion transaction use the same report selection. For open tasks, the latest verified checkpoint in the current revision determines the base and digest. The server filters by source and task attempt before selecting the last result by name or criterion. It retains the evidence at closure for closed tasks. Switching digests can expose earlier reports, so the checkpoint transaction checks the resulting task detail sizes before committing. The overview reads both scopes in one snapshot. Activity shows the evidence recorded for individual attempts. History supplies full metadata and returns an explicit size error if the entire response cannot fit.

## Notes and session completion

Schema 13 stores comment and decision text with the event. Schema 14 stores review reports against the exact plan revision. The history view exposes the text and findings. The command log records metadata only. A pause keeps claims, blocks and open steps intact. Invalid pause and resume transitions return -32024 and -32025 respectively.

Schema 15 associates each session checkpoint with its event. The server compares `if_event_id` against the latest checkpoint in the write transaction. The base commit stays fixed. Snapshot paths, digests and explicitly supplied environment settings are agent reports. A checkpoint in imported Markdown can describe prior work but cannot create a verification result or grant approval.

A [partial checkpoint update](WORKFLOW.md#partial-checkpoint-updates) loads and merges the latest report inside the same immediate transaction. It validates the complete report, including size and source guards, and writes an ordinary `checkpoint-set` event. Both new operations check the encoded reply with its echoed ID before commit.

Only the latest checkpoint in the current revision supplies the session blocker. Finished, paused and unapproved states take precedence in recommendations. In approved, unpaused work a blocker sets the stage to `blocked` and prevents task starts and completion (-32019) and session completion (-32026). Reads and writes derive this state from the checkpoint within their own transactions.

Schema 16 records early reviews and corrections. A task review reply identifies the request event and its source. A correction batch identifies the review event, with one-based finding numbers local to that review. The approved plan remains intact. A focused check for a correction has its own scope. After a final correction, required session checks must pass again.

An explicit [review task](WORKFLOW.md#review-tasks) records a `review-task-added` event and its metadata in `review_activity` in the same transaction. The ID allocator includes drafts. Reserving the ID in `tasks` and `retired_tasks` keeps it out of future plan imports and implementation claims. The response carries the approved revision, `task_id` and `review_task: true`. Corrections also carry `review_id` and `finding`.

The server evaluates ordinary workflow eligibility first and then adds review tasks to the progress view. Early rounds follow the reviewed task. Final rounds follow all plan tasks. Decisions and correction checks determine progress in event order, even after restart. A pending round can receive its own decision. A superseded early round carries `review_superseded: true`. The current revision's review tasks remain visible while a draft is pending.

A timed review uses the existing step and event tables. `step.start` takes one selector and requires `actor: "tdd"` for a correction or `actor: "review"` for a round. The server checks the current recommendation, revision, marker name, role and availability in the write transaction. The step uses the reserved task ID and records `step-started` without `task-started`. A conflicting start returns -32026. The latest step and the associated report determine the marker's state. The original task or session remains the scope of the report.

A matching decision or correction check finishes the active attempt and records `step-finished` with the same invocation and timestamp as the report. The decision closes the round even when it requests changes. Failed checks finish the attempt and leave the correction open. A manual success cannot close a review. The round stores its source pair at start. An early round uses its request ID and source pair even before the first session checkpoint. A matching checkpoint preserves the attempt, and replacing the request interrupts it. Replacing work with another source interrupts the round even if every required check still passes. A stale round interrupted by invalidation or reopening retains its observed end. A new review attempt is necessary before the decision. No migration or backfill is required.

Older clients use the original query fields. The CLI sends the HTTP header `Wip-Work-Time: 1` to request work totals and review attempts. Without it, the server omits the added fields and reports an unfinished review marker as open. The testing task and its attempt remain visible without the header. Work totals are omitted from every nested summary. Both clients read the same snapshot with one request.

The shared clock reads recorded steps and reported correction intervals from a single snapshot. It matches corrections by session, revision, decision and finding. The server clips the intervals to task attempts and removes holds before measuring their union. It repeats the union across tasks and session steps, excluding pauses, draft waits and session blockers. `work.elapsed_us` records completed intervals and `work.running_since` identifies the UTC start of a continuous live interval. Clients add the time since that anchor locally. Repeated reads over unchanged history return the same values. A task without recorded work omits `work`.

[Repeat final testing](WORKFLOW.md#repeat-final-testing) uses the same reserved IDs and event storage. The `testing-task-added` event carries the task and revision. Its `review_activity` report records `round`, `review_id`, `source_revision` and `source_digest`. A `session-verify` report keeps session scope and links to a task attempt through `testing_step_id`. The server verifies the active attempt and source on submission. A successful finish requires all current passes from that round. Supersession appends `testing-task-superseded` and interrupts an outstanding attempt in the same transaction. The existing schema supports these records.

The statistics reader uses one deferred read transaction and one UTC observation time. It keeps the original timer and records the event ID and clipped interval of each contribution. It intersects those intervals with the same unblocked windows, groups by recorded stage, actor and source, then measures each union. Its narrow event projection excludes raw report bodies, prompts, reasons and answers. The dashboard reads this projection directly under the same access checks as Session. See [session statistics](WORKFLOW.md#session-statistics).

A [delivery review](WORKFLOW.md#worktree-delivery) reserves two task IDs in the decision transaction. Each `delivery-task-added` event links a task to the decision in `review_activity`. The usual steps and their events supply actor, UTC times and outcomes. Only a matching `delivery_task` can start these steps. The server checks the current source, review and ordering at start and again before a successful finish. It treats the destination as text.

The server derives the current source in event order within each plan revision. A verified checkpoint fixes it until a different verified checkpoint or successful correction check changes it. The server excludes reports for other digests before selecting the latest result per check name. A return to a previous digest starts a fresh set of checks and requires a fresh approval. Repeated checkpoints for the same pair preserve results. History retains the original events.

The server checks approval, task completion, outstanding findings and passing session checks before accepting final approval. Once the source is known, the required session reports and final approval must identify the same base commit and digest. An early approval cannot satisfy the final review requirement. The server derives the [next action](WORKFLOW.md#decisions-and-evidence) from these records. Finish repeats the checks and requires an approved final review and no open steps. Outstanding work returns -32026. Recording the finish and its event is atomic.

## Command tracking

The authenticated dispatcher records each attributable attempt, including rejected parameters for a known session. Oversized replies, including errors whose echoed ID pushes the envelope over the limit, count as failures with no response byte measurement.

The dashboard and `session.history` share the event and invocation queries. Plain history reads workflow events in event ID order. With `commands=true`, the invocation query filters both rows and totals to IDs strictly below the lookup's own invocation ID. The lookup is retrospective and appears in later logs. Calls after finish and retrospective calls count once in the separate totals.

The statistics readers aggregate invocation counts, server and client milliseconds, response bytes and missing measurements by command, outcome and disjoint scope in the session snapshot. They expose no raw rows. `session.stats` is retrospective, including rejected requests. Its aggregate excludes its own invocation and later IDs. The dashboard reads the same summary without logging a call.

The server records one row per invocation in a separate SQLite `command_invocations` table for [retrospective analysis](WORKFLOW.md#retrospective-analysis). Capture the successful creation of a session and every authenticated command targeting that session. Use the same dispatcher for the CLI and direct RPC clients. Exclude server lifecycle calls, discovery, dashboard browsing and requests that cannot be attributed to an existing or newly created session.

| Field | Meaning |
| --- | --- |
| `invocation_id`, `session_id` | Server-assigned sequence for stable ordering and the owning session. Resolve the project through the session. Clients can reuse JSON-RPC request IDs. |
| `command`, `actor_id`, `task_id`, `step_id` | Canonical command name and known actor, task and step identifiers. Only link records within the session. |
| `started_at`, `finished_at`, `duration_ms` | UTC timestamps and elapsed processing time measured with a monotonic clock. |
| `origin` | `server` for RPC handling or `client` for an input rejection reported by the CLI. |
| `outcome`, `error_code` | `running`, `succeeded`, `rejected`, `failed` or `interrupted` and a stable error code when applicable. |
| `response_bytes` | UTF-8 byte length of the encoded RPC result or error, excluding the envelope. Leave unknown measurements null. |
| `retrospective`, `after_finish` | Whether the call requested the command log or statistics and whether the session was already finished when the call began. |

For an existing session, persist the start before executing the command. Link resulting workflow events to the `invocation_id`. Finalize a successful mutation with its state and events in one transaction. Finalize reads independently and record failures after rolling back any workflow changes. Invocation writes alone never create steps, append workflow events, change session activity timestamps or trigger dashboard notifications.

Recover unfinished invocations as interrupted on startup. Use the recovery time as the observed end and leave the unknown duration null. A retry gets a new ID.

If local validation or file reading fails for a recognized command with a valid session selector, the CLI reports the rejection to the running server via an authenticated internal `invocation.report` call. Send only `session_id`, canonical command, known task or step ID, UTC start time, elapsed milliseconds, the retrospective flag when applicable and the invalid parameters code. Validate the session and record one client rejection with null `response_bytes`. Never dispatch the failed operation or count the report itself. A client that cannot reach the server reports the failure locally and never writes to SQLite.

Keep the log local. Store only the metadata above. Omit raw arguments, prompts, file contents, credentials, request and response bodies, and free-form errors.
