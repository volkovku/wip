# WIP-11 — Store check results reported by agents

Store `task-check <id> <report>` and `session-verify <report>` through `task.check` and `session.verify`. Record the reporter, check name, outcome, plan revision, scope and step timestamps. Accept optional source identifiers, notes and evidence references as supplied.

## Acceptance criteria

- Store a report with a command, a URL and a nonexistent path. Verify that recording and reading it never runs the command, contacts the URL or inspects the path.
- Record a failure, a successful retry and an explicit invalidation. Return the latest outcome for the selected scope and preserve each attempt in history.
- Verify that external changes alone leave status unchanged. Only a submitted transition changes the stored result.
- Keep detailed evidence out of routine responses. Label results with their reporter and time.

[Implementation plan](../TASKS.md) · [Storage boundary](../ARCHITECTURE.md#storage-boundary) · [Report input](../WORKFLOW.md#report-input) · [Decisions and evidence](../WORKFLOW.md#decisions-and-evidence)
