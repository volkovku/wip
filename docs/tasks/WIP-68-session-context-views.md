# WIP-68 — Read a bounded handoff in one query

Extend [session context](../WORKFLOW.md#session-context) for task pickup, verification, review and delivery. Keep the default response compatible and preserve the write rules.

## Acceptance criteria

- Read approved obligations, the selected task and the recommendation in a single transaction. Keep a draft separate and preserve the claim on pause.
- Limit extra encoded JSON to 16 KiB, count omissions exactly and provide recovery commands. Escape controls and keep references inert.
- Match applicable report, request, decision, finding, marker and attempt IDs to the existing queries. Preserve failed attempts and exclude stale delivery work.
- Compare the documented handoff sequences on isolated CLI sessions. Verify at least one third fewer calls and response bytes on the common path. Record separately the cost of a full oversized contract.

## Verification

Run the following command and read the measured invocation counts and response bytes for each fixture.

```sh
go test -count=1 -v ./cmd/wip -run TestSessionContextHandoff
```

The test uses the same transitions in both modes. It measures the approved task, restart with the same claim, final checks, a failed correction and retry, repeat review, failed transfer and destination testing. Both modes include the full checkpoint read before replacement, the compact readiness query and the `session-next` confirmation before each final decision. After starting a marker or delivery step, the compact refresh confirms the same step, actor and source. The oversized case includes one extra `task-show` for the full details. Setup, writes and retrospective queries are outside the totals.

[Implementation plan](../TASKS.md) · [Verification](WIP-65-verification.md)
