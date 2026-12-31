# WIP-83 — Update checkpoints and submit related checks in fewer calls

[Issue 10](https://github.com/volkovku/wip/issues/10) · [Session checkpoints](../WORKFLOW.md#session-checkpoints) · [Batch check reports](../WORKFLOW.md#batch-check-reports)

## Acceptance criteria

- Two writers using the same checkpoint event ID produce one update and one conflict. A subsequent reconciled patch preserves evidence, omitted fields and the fixed starting source. Invalid pairs, unsafe values and oversized documents leave history intact.
- A batch keeps individual event IDs, reporters and steps in input order under one invocation. A failed result remains outstanding. Invalid or interrupted submissions leave no partial evidence.
- A repeated submission returns the original references after a lost response or restart. A changed submission with the same key conflicts. A new attempt has a new key. The server upgrades from schema 019 and removes replay records on session deletion.
- The CLI and RPC accept the existing full and single operations. The companion reporting guide explains recovery and confirmed compatibility fallbacks.

## Reproduce the comparison

```sh
go test -count=1 -v ./cmd/wip -run TestCheckBatchMeasurements
go test -count=1 ./cmd/wip ./internal/rpc ./internal/server/store -run 'CheckBatch|Checkpoint|TaskCheck|SessionVerify|SessionContext|CommandHistory|SessionCommandTracking|ReleaseWorkflow|CriterionReports|SessionExport|FinalReviewSource|Upgrade|InitializedStore|IncompatibleStore|DeleteSession'
```

The test uses the CLI and an isolated authenticated HTTP handler with a fresh store per trial. Each trial starts with an approved plan, a closed task and the same verified checkpoint. The worker knows its event ID. The legacy path reads the checkpoint, replaces it to change the next action and writes Build, Race and Docs separately. The new path patches the action and submits the same three checks in order. Both paths yield the same reports and reach review.

For recovery, the handler commits the last write and drops its answer. The worker reads the verify view to reconcile the single report or replays the original batch. Both paths retain exactly three reports.

The test counts session calls and complete encoded JSON-RPC request and response bodies, including transport IDs and encoder newlines. It counts the generated reply even when the connection drops before delivery. HTTP headers, discovery, setup and measurement queries are excluded. Server time sums the measured invocation durations in milliseconds. Use the printed observations without a speed threshold.

| Path | Calls | Request bytes | Response bytes | Server ms | Recovery calls |
| --- | ---: | ---: | ---: | ---: | ---: |
| Full replacement and singles | 5 | 1,642 | 1,609 | 20 | 0 |
| Patch and batch | 2 | 942 | 520 | 15 | 0 |
| Full replacement and singles, lost reply | 6 | 1,809 | 2,587 | 29 | 1 |
| Patch and batch, lost reply | 3 | 1,647 | 867 | 14 | 1 |

These are observations from one local run. The server logs result or error bytes separately from the full envelope measured here.
