# WIP-22 — Track every session command for retrospective analysis

Record each invocation in SQLite through the common RPC dispatcher. Keep the records separate from workflow events. Provide a shared query for the [dashboard](WIP-09-web-dashboard.md) and [command history](WIP-10-task-handoff.md) to show a session or task timeline and totals by command and outcome.

## Acceptance criteria

- Exercise every registered session command, including creation, reads, rejected writes, retries, completion and reads after completion. Count each call once, including aliases and direct RPC calls. Exclude discovery, server management and dashboard traffic.
- Verify that a local input failure reported for a valid session creates one rejected invocation without running the command. Test invalid session IDs and concurrent sessions with identical task IDs and RPC request IDs.
- Repeat a read twice. Expect two distinct invocation IDs and identical responses with unchanged workflow state, event count and next action.
- Roll back a mutation and preserve its failure record. Restart during another call and retain the interrupted attempt. Verify ordering, timestamps and session isolation after recovery.
- For one active task, read it twice, attempt completion with a missing check, submit a passing report and retry completion. Expect five calls, four successes, one rejection and one task completion linked to the successful retry. Compare elapsed times and response sizes with known test values.
- Inspect the stored records and returned summaries for sensitive input. Include a prompt, a credential, a path and report text in the test fixtures. None may appear in the invocation log.

[Implementation plan](../TASKS.md) · [Invocation storage](../ARCHITECTURE.md#command-tracking) · [Retrospective analysis](../WORKFLOW.md#retrospective-analysis)
