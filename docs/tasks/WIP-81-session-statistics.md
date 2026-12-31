# WIP-81 — Explain session time, attempts and CLI activity

## Acceptance criteria

- Compare the authenticated CLI, JSON and dashboard at a fixed instant. Check empty, measured zero, partial, running and completed histories, including reload and restart.
- Reconcile stage unions with the existing work timer. Show overlaps, historical work beyond the wall interval and non-work by recorded cause.
- Trace retries, observed interruptions, review decisions, corrections, verification rounds and delivery to stable IDs. Keep untimed reviews and superseded attempts visible.
- Keep command summaries separate from raw history. Group by command, outcome and scope. Check missing measurements, rejected input and retrospective reads after completion.
- Bound details, actor and source groups and command summaries. Exercise keyboard navigation, page changes, narrow layouts and access checks in isolated Firefox.

## Verification

Run the focused statistics checks and the [isolated Firefox regression](../INSTALL.md#isolated-firefox-regression).

```sh
go test -count=1 -v ./internal/rpc -run '^TestSessionStatsLarge$'
go test -count=1 ./cmd/wip ./internal/rpc ./internal/server/store ./internal/server/dashboard -run 'SessionStats|Statistics|SessionDuration|ReviewTiming'
```

The large fixture seeds two matching histories with 600 checks and 12 named testing rounds. It prints encoded result bytes for two history reads and one statistics read. It checks all 612 attempt IDs in order across pages.

[Session statistics](../WORKFLOW.md#session-statistics) · [Command tracking](../ARCHITECTURE.md#command-tracking) · [Implementation plan](../TASKS.md)
