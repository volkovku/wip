# WIP-72 — Reject incomplete or malformed handoff replays

Compare two private captures from the [WIP-69 replay](WIP-69-worker-handoff.md#replay). Each isolated test records the continuing path once. The comparison checks the supplied observations. Worker measurements and integration run separately.

## Acceptance criteria

- Check each phase against the fixture's independent command order through end of input. Reject identical omissions, including the task 3 lookup.
- Validate the CLI result for each read. Compare all fields, including new view fields, and the live digest after accounting for the documented run-specific values.
- Return a nonzero exit status on a malformed row, incomplete read or mismatch. Give the trial, phase, one-based row and field without printing the reply.

## Compare two captures

Run from the repository root with the [prepared runtime](WIP-65-verification.md). Keep both directories private and outside the checkout.

```sh
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
left_trial=$(mktemp -d /var/tmp/wip-left.XXXXXX) &&
right_trial=$(mktemp -d /var/tmp/wip-right.XXXXXX) &&
WIP_HANDOFF_REPLAY_DIR="$left_trial" go test -count=1 ./cmd/wip -run '^TestWorkerHandoff$' &&
WIP_HANDOFF_REPLAY_DIR="$right_trial" go test -count=1 ./cmd/wip -run '^TestWorkerHandoff$' &&
go run ./scripts/compare-handoff "$left_trial" "$right_trial"
```

The comparator prints `Matched A=27 B=40` and exits zero only after both trials pass. It reads only `A.jsonl` and `B.jsonl` in each supplied directory. Each line is a JSON object with the exact `command`, the complete JSON `reply` and the SHA-256 `live_digest` of the reader file at that read. Commands and paths in the records are data.

## Read order

Phase A covers five page edits and the checkpoint before final testing. Phase B covers testing, interruption, recovery, review, corrections, repeated testing, delivery and the final history. Spaces group related reads. Every letter occupies one row.

```text
A (27)  TCVPC TCVPC TLCVPC TCVPC TCVPC P
B (40)  PTTTCVPCC TPCVVVPC TCCR RPCP RPCP VVRC DCDCCPH
```

| Code | Command |
| --- | --- |
| T | `session-context --view task` |
| C | `session-context` |
| V | `session-context --view verify` |
| R | `session-context --view review` |
| D | `session-context --view delivery` |
| P | `checkpoint-show` |
| L | `task-show 3` |
| H | `session-history` |

A11 omits the large details and points to A12. B2 records the pending draft, B3 the deliberate file drift and B4 the restored source. B13 through B15 show Layout missing, failed and passed. Findings 2 and 1 use markers 8 and 9 and correction events 62 and 66. The final history ends at event 82.

## Comparison rules

Each trial must use one session UUID and one absolute fixture root. Check the UUID in every reply and the A11 follow-up. Check the root in the working tree, checkpoint snapshots and delivery paths, including history. Replace only the UUID and the root prefix. Keep the `reader`, digest and `destination` suffixes.

Normalize generated `recorded_at` values on history events, review and delivery attempt timestamps, and the elapsed and running values in work and delivery clocks. Validate their types and preserve field presence. Report timestamps such as `check_report.started_at` and `check_report.finished_at` remain comparable.

Compare complete replies and live digests in order. Object key order is irrelevant. Array order, integer identities, nulls, missing fields and additions such as named verification steps remain significant.

A legacy trial may omit named steps throughout. If A3 includes `named_steps`, require it on all 11 verify reads. Both lists are empty except for B31, where `open` contains only session step 20, `Final testing #2`, with null task scope, state `open` and no outcome. Reject missing or inconsistent evidence independently in each trial.

## Failure examples

Removing A12 from both trials produces `left A12 command: expected task-show 3`. Replacing the failed Layout read with the preceding missing result on the right produces `right B14 reply.checks.first.outcome: invalid observation`. An incomplete final history object produces `right B40 row: invalid JSON object` when the left trial is complete.

## Verification

```sh
go test -count=1 -v ./scripts/compare-handoff
go test -count=1 ./cmd/wip -run '^Test(WorkerHandoff|SessionContextHandoff|TaskShow|CheckpointRecovery|TaskHandoffCLI)$'
bash scripts/check-docs.sh
```

[Implementation plan](../TASKS.md) · [Worker handoff](../WORKFLOW.md#worker-handoff)
