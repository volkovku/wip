# WIP-82 — Report token usage and cache efficiency

A reviewer can identify the largest requests, compare reported usage by worker and task, and see the denominator behind a cache percentage. The [workflow](../WORKFLOW.md#reported-usage) describes the optional commands and examples. The [storage boundary](../ARCHITECTURE.md#storage-boundary) applies to all reports.

## Acceptance criteria

- Record a valid sample or gap once per session, worker and sample ID. Verify equivalent retries, lost replies, collisions, concurrent submissions, restarts, finished sessions and deletion. Check invalid reports, maximum sizes, migration from 019 and rollback in an isolated store.
- Keep command attempts separate from workflow history. Compare the same workflow with and without telemetry, including clocks, task versions and review readiness.
- Verify weighted cache coverage, partial data, zero values and absent data. Keep the summary bounded and allow exact lookup and group paging with stable ordering.
- Exercise the opt-in companion adapter against dedicated synthetic worker sources. Include inherited baselines, parent totals, duplicate positions, equal deltas, explicit resets, gaps and interrupted submission. Keep private text and paths out of output, storage, history, dashboard and export.
- Compare Session with the CLI and the optional statistics summary. Check keyboard focus, live updates, reload and narrow layouts in isolated Firefox.

## Verification

Run the [full suite](WIP-65-verification.md) from the wip checkout. For the companion checks use a sibling skills checkout. The adapter integration test requires explicit selection and skips when the variable is absent.

```sh
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
(cd ../skills && bash tests/scripts/run.sh)
WIP_USAGE_ADAPTER="$PWD/../skills/scripts/worker-usage-submit.py" \
  go test -count=1 ./cmd/wip -run '^TestUsageAdapter$'
```

[Implementation plan](../TASKS.md) · [Reported usage](../WORKFLOW.md#reported-usage)
