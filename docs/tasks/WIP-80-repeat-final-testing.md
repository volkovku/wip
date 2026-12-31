# WIP-80 — Track repeat final testing after corrections

P1 · [Issue 7](https://github.com/volkovku/wip/issues/7) · Builds on [review timing](WIP-66-review-timing.md) and [named verification recovery](WIP-71-named-verification-steps.md).

## Acceptance criteria

- After a full review requests repairs, finish its corrections in order. With required checks pending, register a [repeat testing task](../WORKFLOW.md#repeat-final-testing) for the approved revision, decision and corrected source. Observe one task after its fixes and before the next review. Preserve the plan export.
- Run two cycles on B and C. Confirm the second and third testing rounds have different IDs. Reject competing starts, stale finishes, wrong-source reports and premature review. Restore the same active attempt after restart.
- Use a controlled clock. A failed 40-second attempt, a 20-second gap and a 50-second retry total 90 seconds. A nested 10-second check adds no time. Distinguish an untimed task from a measured zero. Exclude holds.
- Keep accepted passes on retry. Require a fresh pass for each failed, missing or invalidated check. Supersede obsolete work on source change, reopen or revision replacement. Preserve older named steps and the initial testing and delivery contracts.
- Compare CLI text, JSON, export, Activity and Firefox. Refresh an active task, observe a failure and retry, then confirm the timer stops. Keep the approved Full plan free of repeat tasks.

## Verification

```sh
go test ./cmd/wip ./internal/rpc -run 'ReviewTask|ReviewTiming|FinalCorrection|TestingRound|Delivery|SessionExport|SessionContext|DashboardSessionStage'
go test ./internal/cli ./internal/server/store -run 'TestingRound|Upgrade'
bash scripts/test-dashboard.sh --quick --case timers
bash scripts/check-docs.sh
```

The quick and full Firefox runs both exercise repeat testing. Run the [full verification suite](WIP-65-verification.md) for shared timing and layout changes. Check the companion handoff instructions with `bash tests/scripts/run.sh` from the skills checkout.
