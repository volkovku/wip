# WIP-84 — Verify the combined reporting and review workflow

[Task list](../TASKS.md) · [Worker handoff](../WORKFLOW.md#worker-handoff) · [Session statistics](../WORKFLOW.md#session-statistics)

## Acceptance criteria

- Match the approved revision, source and current attempt before acting on a worker notice. Preserve the active claim on a stale or duplicate notice. A quiet wait grants no approval. Keep the answer and decision waits tied to their own revision.
- Require the current testing step for all items of a linked batch. A stale step, wrong source or incorrect reporter rejects the entire write. A valid failure stays pending. Replaying a committed batch returns the original event and step IDs, including after a retry or restart.
- Compare a failed 40-second attempt and a 50-second retry after a 20-second gap. A nested 10-second check contributes detail within its attempt. The two attempts account for 90 seconds of work. Review holds, pauses and idle gaps contribute no work.
- Read optional usage and statistics from the same snapshot. A session without samples omits `usage` in statistics. A zero sample remains visible. Replaying a sample leaves the totals unchanged. A fresh store and a store upgraded from schema 019 apply 021 and 022 in that order.
- Use the keyboard to visit Statistics and return to Session. Preserve the selected page and stage on refresh and restore usable focus. Confirm that navigation leaves history and command counts unchanged. Remove the synthetic sessions before checking the empty Projects view.

## Reproduce the workflow

Use isolated fixtures. From the wip root run the following checks with the [offline runtime and Firefox prerequisites](WIP-65-verification.md#run-all-checks).

```sh
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
export WIP_USAGE_ADAPTER="$PWD/../skills/scripts/worker-usage-submit.py"
go test -count=1 -v ./cmd/wip ./internal/rpc ./internal/server/store -run 'TestingRound|CheckBatch|SessionStats|Usage|Upgrade|IdleCoordinator|WorkerHandoff|PlanWait|AnswerWait|Delivery'
(cd ../skills && bash tests/scripts/run.sh)
bash scripts/check-docs.sh
bash scripts/test-dashboard.sh --quick --case timers
bash scripts/test-dashboard.sh --quick --case approval
```

[Repeat testing](WIP-80-repeat-final-testing.md) and [batch reporting](WIP-83-reporting.md) meet in `TestTestingRoundBatch`. The initial report passes Build and fails Browser. A retry supplies Browser on a fresh attempt. A later invalidation requires a new Build pass. The test compares history before and after stale submissions and exact replays.

`TestSessionStatsUsageRound` uses that public workflow with [statistics](WIP-81-session-statistics.md) and [usage](WIP-82-token-usage.md). Two requests with 386008 and 1000 input tokens yield 387008 input, 14084 cached, 372924 uncached and 47 output. The CLI, JSON and dashboard share the same bounded totals. `TestSessionStatsTestingRoundClock` uses a controlled clock. `TestTestingRoundEarlyReviewClock` verifies that a report during a hold cannot add time.

`TestIdleCoordinatorRepeatTesting` exercises [worker notifications](WIP-79-idle-coordination.md) across attempts. It delivers a stale completion after a new testing step starts, then repeats the scenario during destination testing. Only the current owner can advance each stage. The [early review](WIP-78-early-review.md) and [destination checks](WIP-77-destination-verification.md) retain their separate evidence and decisions.

Run the full suite on the combined source before independent review. Following clean approval, compare the transferred files and run the complete destination checks on that copy. The focused examples supplement those checks.
