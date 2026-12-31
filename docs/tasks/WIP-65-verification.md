# WIP-65 — Measure and speed up verification

Use a private working directory and the same Go version, CPU limits, cache state and test selection for comparisons. Record competing jobs. A single measurement can vary with machine load.

## Measure a focused run

From the repository root, use Bash, GNU time, jq and ripgrep. Pass Go test package and selection arguments to the wrapper.

```sh
bash scripts/measure-go.sh --expect github.com/volkovku/wip/internal/rpc:TestQueryLimits ./internal/rpc -run '^TestQueryLimits$'
bash scripts/measure-go.sh ./cmd/wip -parallel 4 -run 'Test(IsolationGuard|DistinctOwnershipScopes|SessionStartPrompt|DashboardPlanNavigation|EditorAdd|DashboardSessionStage)$'
bash scripts/measure-go.sh -race ./internal/rpc -run 'Test(HandoffDisplayBoundary|QueryLimits)$'
```

The wrapper uses `go test -count=1 -json`. It prints observed counts, wall, user and system time and peak resident memory in KiB. Private summaries keep individual test and package timings. Parallel test times can overlap. Peak RSS is the largest reported process footprint, not a sum across processes. Check the original JSON stream, diagnostics and resource report in the printed directory. Use [WIP-73](WIP-73-verification-output.md) to require an exact pass and inspect its row. Remove private logs after review.

## Run all checks

Prepare the [offline translation runtime](../TRANSLATION.md) and [isolated Firefox dependencies](../INSTALL.md#isolated-firefox-regression). Use Bash 5.1 or later, jq, GNU time, util-linux `setsid`, Git, ripgrep, Go 1.27 or newer and the repository's build prerequisites. Export `WIP_BROWSER_PREFIX` and run from the repository root.

```sh
bash scripts/verify.sh
```

The runner starts at most three checks at a time. It sets `GOMAXPROCS=4`, limits Go package concurrency to two and uses four independent test workers. Ordinary tests, race tests and the release build start together. Firefox starts after a successful build, then the offline release test uses the same binary. Vet, documentation and dedicated embedded translation tests fill the available slots. The documentation check validates relative paths, the task entry, formatting and the Git diff.
The runner ignores inherited Go flags and persisted Go defaults so test filters cannot silently narrow the suite. It checks each required embedded translation result, including both languages, size limits and the legacy cache.

Wait for the same process and check its exit status. For a failure, inspect the named log in the private directory. The printed directory contains a log, command, status, timestamps and resource report per check. Go and race summaries list individual test and package timings. The Go test processes run in private PID namespaces to clean up detached fixtures on cancellation. Resource reports time the command inside the namespace. Firefox resources measure Node and its reaped descendants inside the private namespace. The outer wrapper has a separate report. Peak RSS is a process maximum and CPU time may exclude detached servers and nested namespace children. Compare offline release checks by wall time. The runner exits unsuccessfully if any check fails. Status 125 marks a check blocked by a failed build. Cancellation stops the active process groups and marks unfinished checks. Keep the directory private and remove it after reviewing the logs.

## Compare runs

For `TestQuerySnapshot`, use the [signed RPC diagnostics and matched-load comparison](WIP-76-query-snapshot.md). Check the transaction attempt, tracking phase and pool waits independently. Verify the 96 finished invocations on a successful run.

Use the same focused filters in both revisions and record command-level resources, package and individual test elapsed times. Compare `-parallel 4` and `-parallel 8` with `-shuffle=on -count=2`. Independent CLI fixtures share one build and get a unique private scope each. Environment-changing tests remain serial. The pending approval and HTTP streaming checks wait past their real deadlines. The export stability check crosses a whole second.


## Acceptance criteria

- Compare uncached timings and resource use on equivalent inputs.
- Build the isolated test CLI once per run and keep fixture servers independent.
- Exercise independent tests concurrently while preserving deadlines and real size boundaries.
- Run focused Firefox cases and the complete isolated suite with evidence on demand or failure.
- Keep a separate result and log for every full verification check.

[Implementation plan](../TASKS.md) · [Firefox regression](WIP-59-firefox-regression.md)
