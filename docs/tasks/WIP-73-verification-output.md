# WIP-73 — Show concise verification failures

Use the [WIP-65 prerequisites](WIP-65-verification.md) and run the scripts from the repository root. Keep the directory printed after `Logs:` private. Wait for the same process to finish and check its exit status. A successful full run reports the Go and race pass and skip counts and confirms all eight checks. The dedicated checks still require Firefox evidence, the offline release pass and all eight embedded translation results.

For each failure, the runner prints the check, exit code, log path and up to three diagnostics. It reports omitted entries and truncation. Go failures use the package and full subtest name when available. A failed build blocks Firefox and offline verification with status 125. Cancellation preserves completed results and marks unfinished checks with the signal exit code.

## Confirm a focused test

```sh
bash scripts/measure-go.sh --expect github.com/volkovku/wip/internal/rpc:TestQueryLimits ./internal/rpc -run '^TestQueryLimits$'
```

Repeat `--expect PACKAGE:TEST` before the Go arguments to require multiple exact passes. Include the import path and full subtest name, as in `example.org/a/b:TestRead/part/one`. Without expectations the wrapper reports observed results. Both modes require uncached test passes. Match each package start to one terminal result and each test run to one result within that package attempt. Reject unmatched finishes, unfinished restarts and tests that cross package boundaries. A completed test or package may run again. A filter that matches nothing fails even when Go exits zero.

```sh
bash scripts/measure-go.sh ./internal/rpc -run '^TestNoSuchTest$'
```

Use the directory from the first run for `work` and inspect the exact row.

```sh
awk -F '\t' '$1 == "test" && $2 == "github.com/volkovku/wip/internal/rpc/TestQueryLimits" && $3 == "pass"' "$work/summary"
```

The focused wrapper saves `events.json`, `diagnostics`, `resources`, `summary`, the command and the underlying status. A verification failure can therefore accompany a zero command status.

## Check the scripts

```sh
go test -count=1 -v ./scripts -run '^Test(GoEventLifecycle|MeasureGo|Verify(Coverage|Failures|Cancellation))$'
```

The fixtures use synthetic child commands. Confirm the five named tests ran. Check the combined console size with `wc -c` for one and 1,000 passes, and inspect the retained timings. Check incomplete and cached streams, dedicated coverage, concurrent failures, blocked checks and cancellation. Each successful console must fit within 1,024 bytes. Each failed check must fit within 4,096 bytes.

[Implementation plan](../TASKS.md) · [Workflow](../WORKFLOW.md)
