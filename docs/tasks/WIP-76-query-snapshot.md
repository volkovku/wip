# WIP-76 — Read session snapshots while recording writes

A signed status or next request opens one SQLite transaction for its workflow data. Both queries now use a read-only transaction. In the pinned driver this selects deferred `BEGIN`, so a reader can remain open while a writer records an invocation. The first read establishes the snapshot. All subsequent reads in that transaction use the same snapshot. Adjacent requests may observe different revisions.

The [earlier load experiment](WIP-74-load-diagnostics.md) recorded `Could not record query` during `TestQuerySnapshot`. That error can come from either end of tracking. The earlier report gives neither the underlying SQLite class nor transaction timing. The controlled experiment below demonstrates one way to produce the error. The historic failure remains unattributed.

## Reproduce the comparison

Follow the [verification procedure](WIP-65-verification.md) with the prepared offline runtime and Firefox dependencies. Use separate private logs, keep the same build cache and CPU affinity and run one suite at a time. Start from the unchanged commit `fd92e479edabaf37a624d73c82f93891dfcff8e3`. For the diagnostic comparison, retain the original transaction mode by passing nil transaction options in the status and next handlers. Run the snapshot alone, the RPC race package and the full runner. For the fixed comparison restore the two read-only options and run the same package and runner.

```sh
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp GOMAXPROCS=4 GOFLAGS= GOENV=off
export WIP_BROWSER_PREFIX="${WIP_BROWSER_PREFIX:?Set the prepared Puppeteer prefix}"
unset WIP_RELEASE WIP_VERIFY_EMBEDDED
umask 077
taskset -pc "$$"
cat /proc/loadavg
sha256sum internal/server/libre/assets/runtime.tar.gz
go test -race -count=1 -p=2 -parallel=4 ./internal/rpc -run '^TestQuerySnapshot$' -v
bash scripts/measure-go.sh --expect github.com/volkovku/wip/internal/rpc:TestQuerySnapshot ./internal/rpc -run '^TestQuerySnapshot$'
go test -race -count=1 -json -p=2 -parallel=4 ./internal/rpc
bash scripts/verify.sh
```

On the original source, run both focused snapshot commands and the runner. On the diagnostic source, run the focused race command, the RPC race package and the runner. Omit `TestQuerySnapshotReaderConcurrency` from that source because the controlled regression was added after the comparison. Run that test separately with both transaction modes.

Record UTC timestamps, the one-minute load average before and after each command, `/usr/bin/time -v` output and the exit status. Match `TestQuerySnapshot` continuation and completion in the Go streams to the job intervals. Compare the embedded translation log to the ordinary and race summaries. Keep the unfiltered logs private.

## Measurements

All starts are UTC on 2026-12-31. Go 1.27.5-X:nodwarf5 ran on Linux amd64 CPUs 0–17 with GOMAXPROCS=4, four parallel test workers and at most two concurrent packages in the runner. The runner used three job slots. The test process had no CPU or memory quota in its control group. The pool had no open connection cap. The server used WAL, a 5,000 ms busy timeout and the same prepared runtime archive (SHA-256 `a06160ce4afb8603533b0caef79131b647a5234d115c2469589eb189306f96ac`) and Puppeteer 26.3.0 throughout. The build cache was retained, so first runs could include compilation. Go test results were uncached. Load is the host's one-minute average, including unrelated processes. Peak RSS is the largest reported process footprint in KiB.

| Source and case | Start | Load | Wall (s) | Peak RSS | Snapshot (s) | Exit |
| --- | --- | --- | ---: | ---: | ---: | ---: |
| Original race focus | 07:15:29 | 0.34 → 0.48 | 14.86 | 309192 | 7.50 | 0 |
| Original ordinary focus | 07:15:49 | 0.45 → 0.73 | 3.43 | 265728 | 0.47 | 0 |
| Original runner | 07:15:56 | 0.67 → 3.54 | 298.77 | 1235552 | 0.66 / 10.92 | 1 |
| Diagnostic race focus | 07:28:56 | 0.49 → 0.57 | 12.28 | 313164 | 7.90 | 0 |
| Diagnostic race package | 07:29:15 | 0.52 → 2.38 | 173.52 | 830904 | 9.52 | 0 |
| Diagnostic runner | 07:32:14 | 2.19 → 3.49 | 308.29 | 1232384 | 0.97 / 14.41 | 0 |
| Fixed race regressions | 07:39:14 | 1.00 → 1.08 | 22.52 | 314256 | 7.51 | 0 |
| Fixed race package | 07:39:44 | 0.99 → 3.03 | 177.67 | 691764 | 8.23 | 0 |

For the two runner rows, snapshot times are ordinary and race. Wall time and peak RSS are for the outer runner. The race job alone reported 1,257,704 KiB and 1,259,100 KiB respectively. The original runner failed in the ordinary CLI job at 07:18:37 when `TestDrainOnStop/successor` reported an invalid owner fingerprint during cleanup. The focused `go test -count=1 -p=2 -parallel=4 ./cmd/wip -run '^TestDrainOnStop$' -v` passed on the unchanged source at 07:21:10 (3.03 s wall, load 2.76 → 2.70). The diagnostic runner passed all eight jobs. Both original and diagnostic snapshots passed in both Go jobs.

| Source | Ordinary snapshot | Race snapshot | Embedded translation | Offline limits / many sentences (s) |
| --- | --- | --- | --- | ---: |
| Original | 07:16:20.293–07:16:20.949 | 07:18:58.779–07:19:09.700 | 07:18:32–07:20:03 | 52.75 / 19.53 |
| Diagnostic | 07:32:35.746–07:32:36.715 | 07:35:19.154–07:35:33.563 | 07:34:52–07:36:22 | 54.85 / 20.04 |

The ordinary snapshots overlapped Firefox. Both race snapshots ran entirely inside the embedded translation interval, after the ordinary Go job had finished. All eight embedded results passed in both suites. These runs cannot establish that translation caused the earlier failure or that the additional instrumentation changed its frequency. The final full run is recorded separately in the verification report to keep its source fixed.

## Controlled failures

```sh
go test -count=1 -p=2 -parallel=4 ./internal/rpc -run '^TestQuerySnapshot(Diagnostics|BeginCancellation|Accounting|ReaderConcurrency)$' -v
```

The signed handler uses a private database per fixture. The fixture supplies an in-process observer on each request. Only the test prints the method, iteration, UTC start, elapsed times, transaction attempt and result, pool wait deltas and fixed classes. A missing transaction is marked unavailable. An error in cleanup can replace an earlier public error. The test records both operations. The diagnostic excludes driver messages, raw payloads and credentials.

SQLite triggers fail the tracking insert, plan import, approval event and tracking update. A missing table fails the read. The combined read and finish case preserves both failure classes while returning the original generic tracking error. A canceled context after the tracking insert reaches the transaction start as canceled. The dispatcher still finishes the invocation using a context independent of request cancellation. An incomplete history fails the accounting check.

The concurrent fixture races 16 alternating import and approval pairs against 32 pairs of status and next reads. A pending successor can coexist with an approved active revision. Status reports the issue goal. Next reports the active revision's exact Odd or Even goal, or the issue goal before the first plan. The test checks each response independently, then reads the invocation log after both workers finish. It requires 96 distinct ordered IDs, 16 imports, 16 approvals, 32 status calls and 32 next calls. Each record must have a successful outcome, timestamps, duration and response size. The diagnostic fixture, package and both concurrent jobs each reported 96 finished calls and zero pool waits.

## Transaction contention

The store configures the driver to use `BEGIN IMMEDIATE` for the default transaction mode. Before the fix, the two workflow queries could reserve the writer lock even before the first SELECT. In the controlled test, an observer invokes a separate signed import immediately after a reader opens its transaction. The import needs a write for tracking before it can begin its own transaction. This test forces the overlap without sleeps, retries or changed deadlines.

| Reader | Tracking failure before fix | Import after fix |
| --- | ---: | ---: |
| `session.status` | 5.012 s | 5.64 ms |
| `session.next` | 5.013 s | 4.36 ms |

Both pre-fix imports failed with SQLite busy at tracking start. The import transaction never started. Both reported zero connection-pool waits. The SQLite busy timeout applies inside the driver. Pool statistics measure waiting for a connection across the pool and cannot identify the duration of a lock wait. A `BeginTx` measurement includes acquisition and driver work. Tracking start and finish are separate SQL statements. Successful plan transitions finalize their invocation inside the immediate transaction. Each query keeps its statements inside one transaction. The read transaction ends by rollback before the dispatcher finishes tracking.

After the fix the import committed while the reader was open. Both readers saw a pending first revision. This establishes that a reader could block the tracking insert during the forced overlap. It does not show that a production read held the writer lock for five seconds, or that the original failure had the same cause. Tracking itself still writes and can contend with genuine writers.

The controlled interleaving failed at 07:37:54 (11.84 s wall, load 2.30 → 1.94) and passed at 07:38:32 (2.41 s wall, load 1.38 → 1.38). Both commands used the original five-second busy timeout. The earlier attribution tests first failed on missing operation details and then missing timestamps. The accounting test first failed on an undetected incomplete history. All passed after the corresponding checks were implemented.

## Focused regression check

```sh
go test -count=1 ./internal/rpc ./internal/server/store -run 'QuerySnapshot|Tracking|CommandHistory|PlanTransactions|RecoverInvocations|Cancel' -v
bash scripts/check-docs.sh
```

## Acceptance criteria

- Preserve the original concurrent fixture, deadlines, snapshot assertions and invocation tracking.
- Distinguish tracking start, read, import, approval and tracking finish with bounded diagnostics. Report unavailable measurements explicitly.
- Keep one snapshot per read, verify the recorded calls and exercise the observed writer conflict through signed requests.
- Compare the original and diagnostic suites and record the final full verification separately.

[Implementation plan](../TASKS.md) · [Agent queries](../ARCHITECTURE.md#agent-queries) · [Command tracking](../ARCHITECTURE.md#command-tracking)
