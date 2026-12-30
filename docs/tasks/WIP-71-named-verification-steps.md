# WIP-71 — Recover named verification steps

Use the [verification view](../WORKFLOW.md#session-context) to recover an ordinary attempt after a lost reply. Keep the workflow and ownership rules in [worker handoff](../WORKFLOW.md#worker-handoff).

## Acceptance criteria

- Match session and task-scoped starts to the exact open IDs, including repeated names and overlapping attempts. Preserve an open step across restart and a same-name passing report. Move only the finished ID to recent history in finish event order.
- Exclude claims, review, delivery and report steps. Keep queries deterministic and read-only with one tracked invocation. Preserve older response shapes and distinguish unavailable information from complete empty lists.
- Fit whole entries and omission metadata within 16 KiB. Check the exact encoded boundary, a one-byte overflow, a near-limit plan and malformed RPC responses.
- Reconcile competing starts, omissions and stale evidence without guessing an ID or retrying a mutation. Confirm [all three start forms](../WORKFLOW.md#steps-and-notes) at their eligible stages.

## Verification

```sh
go test -count=1 -v ./cmd/wip ./internal/rpc -run 'Test(SessionContext|SessionStep|TaskStep|Step|ReviewTiming|Delivery|WorkerHandoff)'
bash scripts/check-docs.sh
```

`TestSessionContextVerifyNamedRetry` runs the same isolated sequence twice. It recovers the first lost reply, interrupts that step, records a failed retry and passes the check while the third step is still open. It finishes the last ID explicitly. Both paths observed IDs 1, 2 and 3 with outcomes `interrupted`, `failed` and `succeeded`. Both ended at `review` with zero pending checks.

The test reads `session-history --commands --json` after each run. It counts only comparable reads and sums their `response_bytes`. The history path reads compact context and full workflow history at each observation. The updated path reads the verify view once per observation. Setup, writes, retrospective queries and separate fallback trials stay outside the totals.

| Path | Reads | Response bytes |
| --- | ---: | ---: |
| Compact context and history | 16 | 18,708 |
| Verify view | 8 | 8,158 |

These totals describe one run. Encoded values can vary with the recorded timestamps. The test checks each start and finish independently and rejects full workflow history reads on the updated path.

[Implementation plan](../TASKS.md) · [Session context views](WIP-68-session-context-views.md) · [Verification](WIP-65-verification.md)
