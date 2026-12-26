# WIP-06 — Store revisioned plans

Define and document a small Markdown import format for the goal, shared constraints, tasks, examples, acceptance criteria and checks. Parse imports with Goldmark. Export Markdown and render a full HTML preview with `html/template` from the saved SQLite revision.

## Acceptance criteria

- Import a five-task example, insert a correction and reorder tasks. Preserve existing IDs and references. Reject duplicate IDs without changing the saved plan.
- Verify that the preview and export show the same revision and requirements. Reject invalid input without losing the previous revision.
- Send the explicitly imported Markdown as RPC data. Include image and link references and verify that import and preview make no external requests.

[Implementation plan](../TASKS.md) · [Agent workflow](../WORKFLOW.md#agent-workflow) · [Human workflow](../WORKFLOW.md#human-workflow)
