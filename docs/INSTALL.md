# Install wip and finish a first session

Use a Linux account with a private runtime directory. The server runs once per machine. On a shared machine, check with the current owner before stopping or replacing a running server. These examples assume a fresh installation and an empty working directory for the example files.

## Build and start

From the repository root with Go 1.27 or newer and the module dependencies available, build one executable. The installed program needs neither Git nor the Go toolchain. The server embeds the dashboard, migrations and offline translation runtime. See the [build prerequisites, sizing and redistribution notes](TRANSLATION.md).

```sh
bash scripts/prepare-libretranslate.sh
CGO_ENABLED=0 go build -o wip ./cmd/wip
install -Dm755 wip "$HOME/.local/bin/wip"
export PATH="$HOME/.local/bin:$PATH"
wip --help
wip server-state
```

If you receive the executable directly, put it on your PATH and start with the last two commands. Expect `stopped` on a clean machine. The dashboard is readable by anyone who can reach the loopback port by default. To require a password, run `wip password-set` before startup and sign in as `wip`. The [password commands](WORKFLOW.md#dashboard-password) manage the verifier offline.

```sh
wip server-start
wip server-state --json
wip project-list
```

Startup prints a loopback URL ending in `/rpc`. A second start returns the same address. Replace `/rpc` with `/dashboard/` in a browser. The empty project list has no rows. If state is `unavailable`, check the owner and runtime directory before retrying. The CLI never starts a missing server on demand.

### Isolated Firefox regression

Run this optional check from the repository root after preparing the offline translation runtime and building `./wip` as above. It needs Linux with Bubblewrap network namespaces, Firefox, Node.js 26 and `puppeteer-core` 26.3.0. Install the browser dependency separately from the checkout. The Go build and ordinary tests use no Node.js packages.

```sh
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
browser_prefix=$(mktemp -d /var/tmp/wip-browser-deps.XXXXXX)
npm install --prefix "$browser_prefix" --no-save --ignore-scripts puppeteer-core@26.3.0
WIP_BROWSER_PREFIX="$browser_prefix" bash scripts/test-dashboard.sh ./wip
```

Reuse an existing prefix with the same version if available. Set `WIP_FIREFOX` to an absolute executable path when Firefox is outside PATH. With `WIP_BROWSER_PREFIX` exported, use these commands from the repository root.

```sh
bash scripts/test-dashboard.sh --quick --case approval
bash scripts/test-dashboard.sh --quick --case timers
bash scripts/test-dashboard.sh --full --evidence
```

With no arguments the wrapper runs the full suite against `./wip`. A positional binary path overrides that default. Quick mode runs both focused cases unless `--case` selects one. Approval checks project filters, queued requests, live focus and approval before and after reload. Timers checks active, paused, idle and finished states. It also follows Statistics by keyboard, checks retry details, pages through attempts and reloads a completed report. Both use 1440 and 320 CSS pixels. Full mode includes translation and checks all seven widths. Each scenario reports elapsed milliseconds.

On a failed browser assertion the wrapper retains a screenshot and prints its path. Use `--evidence` to retain screenshots on success too. Setting `WIP_BROWSER_EVIDENCE` to a private directory outside the checkout enables capture and creates a fresh screenshot subdirectory there.

The wrapper uses a separate network namespace and private XDG directories. It refuses to run without isolation because the service socket is shared across data directories. It checks `server-state` before startup, starts the supplied binary, checks the reported endpoint with `server-state --json`, replaces `/rpc` with `/dashboard/` and opens the page in headless Firefox. It stops the fixture server and removes temporary data on exit.

Expect `PASS isolated Firefox dashboard`. The suite checks the session overview and Activity at widths from 320 to 1920 CSS pixels. It follows the Activity link by keyboard, checks a saved command link and verifies that a visible entry on page 2 stays within one pixel through five updates. It also checks live updates, translation, approval and deletion. It also checks clear corrections, a pending draft and both delivery stages on synthetic sessions. A failed assertion identifies the affected state. The wrapper never needs a running user service.

## Record a plan

Work in an empty directory. These commands create an example session and two local files. The session ID is the selector for every subsequent command on this session. The branch and working tree are labels, so the path need not exist.

```sh
session_id=$(wip session-start --project-id reader --branch demo \
  --working-tree /missing/reader --issue "Keep the selected link visible")
printf '%s\n' "$session_id"

cat > plan.md <<'PLAN'
# Keep the selected link visible

## Requirement 1
Keep navigation local.

## Checks
- Build

## Task 1 Preserve link selection
Resize with the second of two identical targets selected.

### Criterion 1
The second link remains selected while visible.
PLAN

wip plan-validate plan.md --session-id "$session_id"
wip plan-import plan.md --session-id "$session_id"
wip plan-preview --session-id "$session_id" > preview.html
```

Inspect the offline preview before approving revision 1. The Markdown heading levels distinguish the goal, shared rules, tasks and local rules. Task IDs remain stable when the display order changes. See the [complete format](WORKFLOW.md#plan-revisions) and [editing commands](WORKFLOW.md#task-editing-and-dependencies). Each new revision needs approval and its own check results.

## Hand off work and report results

The reports below are synthetic. For a real session, run the checks yourself and substitute your observations, times and evidence. A successful command means that the agent's report was stored. Keep the snapshots outside the checkout. The paths in these reports are references. Include only environment settings that are safe to share with dashboard readers.

```sh
wip plan-approve --revision 1 --session-id "$session_id"
wip session-next --session-id "$session_id"
step_id=$(wip task-start 1 --actor Ada --session-id "$session_id")
wip task-handoff 1 --session-id "$session_id" \
  '{"reporter":"Ada","done":["Prepared two links"],"remaining":["Check resize"],"decisions":[],"uncertainties":[]}'
wip step-finish "$step_id" --outcome succeeded --session-id "$session_id"

wip task-show 1 --session-id "$session_id"
wip task-start 1 --actor Ben --session-id "$session_id"
wip task-check 1 --session-id "$session_id" - <<'REPORT'
{"reporter":"Ben","revision":1,"criterion_id":1,"name":"Selection","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z","source_revision":"abc123","source_digest":"digest-A","evidence":["/missing/resize.log"]}
REPORT
wip checkpoint-set --session-id "$session_id" - <<'REPORT'
{"reporter":"Ben","revision":1,"if_event_id":0,"base_commit":"abc123","initial_snapshot":"/missing/start","verified_snapshot":"/missing/selection","verified_digest":"digest-A","check_refs":["Selection"],"environment":{},"next_action":"Run the final build"}
REPORT
wip checkpoint-show --session-id "$session_id"
wip task-done 1 --actor Ben --session-id "$session_id"
wip session-verify --session-id "$session_id" \
  '{"reporter":"Ben","revision":1,"name":"Build","outcome":"passed","started_at":"2026-12-27T09:01:00Z","finished_at":"2026-12-27T09:02:00Z","source_revision":"abc123","source_digest":"digest-A"}'
wip session-next --session-id "$session_id"
wip session-review --session-id "$session_id" - <<'REPORT'
{"reporter":"Cara","revision":1,"decision":"approved","findings":[],"source_revision":"abc123","source_digest":"digest-A"}
REPORT
wip session-finish --session-id "$session_id"
wip session-status --session-id "$session_id"
```

Expect a review request after the passing build report and a finished session with one completed task after approval and closure. Open the session by its UUID and choose **Activity** to inspect its timeline. The [report commands](WORKFLOW.md#report-input) accept a single JSON object inline or `-` with the object on stdin. Malformed or incomplete reports leave workflow history unchanged. A rejected call may still appear in the separate command log.

If work resumes before closure, compare the actual source with the recorded base and digest. Use the event ID from `checkpoint-show --json` as `if_event_id` for a replacement checkpoint. When the source changes, supply fresh final checks and a review for the new snapshot.

## Recover a session and inspect calls

From a new shell as the same user, use the same runtime directory and run these two commands.

```sh
wip project-list
wip session-list --project-id reader --json
```

Copy the chosen `session_id` into the shell variable of that name. Keep the existing value if continuing in the original shell. The history includes the handoff, the check evidence and the review. The command log records metadata including client rejections and retries. Every lookup is a separate call.

```sh
wip plan-show --session-id "$session_id"
wip session-export --session-id "$session_id" > handoff.md
wip session-history --session-id "$session_id"
wip session-history --session-id "$session_id" --commands --json
wip server-stop
wip server-state
wip server-start
wip session-status --session-id "$session_id"
```

Expect `stopped` after shutdown. The port can change on restart. The session UUID, finish time and reports persist. Compare the completed task, checkpoint and final review in `handoff.md` with the dashboard. Keep the report private as it can contain local paths and agent notes. To restore the service and all its history, use a database backup.

## JSON-RPC example

The CLI handles discovery and authentication. For a separate local client, follow the [server lifecycle and authenticated HTTP contract](ARCHITECTURE.md#server-lifecycle). After verifying the live owner's private discovery record, POST the exact UTF-8 request bytes to its endpoint with `Content-Type: application/json`. Set `Authorization` to `Wip ` followed by the lowercase hexadecimal HMAC-SHA256 of those bytes using the credential string as the key. Never send the credential itself or follow redirects. An example request for a known session follows.

```json
{"jsonrpc":"2.0","id":7,"method":"session.next","params":{"session_id":"51a935b3-1f24-4832-92e4-712ce2504917"}}
```

Replace the example UUID before signing. Check the echoed request ID and either `result.action` or `error`. The request ID need only identify this exchange. See the [method reference](ARCHITECTURE.md#http-json-rpc) and [command flags](WORKFLOW.md#session-commands). A missing response to a mutation leaves its outcome uncertain. Read history before retrying.

## Files and offline backup

| Purpose | Linux location |
| --- | --- |
| Sessions, revisions, translations, checks, history and calls | `${XDG_DATA_HOME:-$HOME/.local/share}/wip/wip.db` |
| Optional [translation provider](TRANSLATION.md#choose-a-translation-provider) | `${XDG_CONFIG_HOME:-$HOME/.config}/wip/config.json` |
| Dashboard password verifier, when configured | `${XDG_CONFIG_HOME:-$HOME/.config}/wip/dashboard-password` |
| Private runtime endpoint and credential | `${XDG_RUNTIME_DIR:-/run/user/$(id -u)}/wip/server.json` |

Keep the database and backups private. They contain imported text, evidence references and successful translations. The server retains translations with their sessions without a time limit. Referenced files are external. Keep the password configuration separately and let the next start create a fresh runtime record.

Before upgrading from schema 17, take the offline backup below and verify it. The next server start installs session deletion (schema 18) and the translation cache (schema 19) in one transaction. Older binaries reject a newer schema. To roll back, restore the pre-upgrade backup into a fresh private data directory with the matching old binary. Changes after the backup will be absent.

For an offline backup, stop work and shut down the running server first. Keep other clients stopped during the copy. The following example uses the SQLite command-line utility to produce a consistent standalone database in a new private directory. Store the resulting file on durable storage.

```sh
wip server-stop
wip server-state
```

Continue only after seeing `stopped`. Use a shell that stops on errors.

```sh
umask 077
db="${XDG_DATA_HOME:-$HOME/.local/share}/wip/wip.db"
backup=$(mktemp -d "$HOME/wip-backup.XXXXXX")
(cd "$backup" && sqlite3 -readonly "$db" '.backup wip.db')
sqlite3 -readonly "$backup/wip.db" 'PRAGMA integrity_check'
printf '%s\n' "$backup"
```

Expect `ok`. To test a restore, keep the original service stopped and start a server with a fresh data root. A subshell keeps the override local. Use the same or a compatible newer binary because startup can apply migrations.

```sh
(
  set -e
  XDG_DATA_HOME=$(mktemp -d "$HOME/wip-restore.XXXXXX")
  export XDG_DATA_HOME
  printf 'Restored data root %s\n' "$XDG_DATA_HOME"
  install -Dm600 "$backup/wip.db" "$XDG_DATA_HOME/wip/wip.db"
  chmod 700 "$XDG_DATA_HOME/wip"
  wip server-start
  trap 'wip server-stop' EXIT
  wip session-list --project-id reader
  wip session-status --session-id "$session_id"
  wip plan-export --session-id "$session_id"
  wip session-history --session-id "$session_id" --json
  wip session-history --session-id "$session_id" --commands --json
)
```

Compare project and session IDs, plan revisions, step times, evidence, events and the prefix of calls present at backup time. Inspection adds calls. To adopt a restored database, keep the verified private data root and set `XDG_DATA_HOME` to its absolute path for subsequent starts. To resume with the original database, run `wip server-start` outside the subshell.
