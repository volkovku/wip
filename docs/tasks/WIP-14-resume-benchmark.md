# WIP-14 — Measure a fresh agent's ability to resume

Use the same recorded feature states with the existing shell queries and with `wip`. Include duplicate link targets, a check marked stale by an agent and a pending final review. Give each worker only the plan location or session ID.

## Acceptance criteria

- Record the next action chosen, recovered acceptance criteria, bytes read and number of full-plan reads for each case. Document mistakes alongside the measurements.
- Use the [command log](../WORKFLOW.md#retrospective-analysis) to count calls, repeated lookups, failures and full-plan requests before the first correct action. Compare RPC response sizes and processing times separately from the worker's measured input and elapsed time.
- Verify that the browser shows the same progress and outstanding decision as the CLI at each checkpoint.

[Implementation plan](../TASKS.md) · [Agent workflow](../WORKFLOW.md#agent-workflow) · [Human workflow](../WORKFLOW.md#human-workflow)
