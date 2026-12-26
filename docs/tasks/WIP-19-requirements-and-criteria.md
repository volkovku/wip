# WIP-19 — Manage requirements and acceptance criteria

Implement `requirement-add`, `requirement-edit`, `requirement-delete` and `requirement-list` for shared and task-specific requirements. Implement `criterion-add`, `criterion-edit`, `criterion-delete` and `criterion-list` for task acceptance criteria.

## Acceptance criteria

- Return a stable ID on creation. Edit and delete by ID within the selected session. Reject unknown records and invalid task references.
- Give two tasks one shared requirement and distinct local requirements and criteria. Verify that the filtered lists and `task-show` include only the applicable entries.
- Check preview and Markdown export after each change. Retain the prior revision and its reports. An edit requires fresh approval. Read-only lists preserve approval and event counts.

[Implementation plan](../TASKS.md) · [Requirements and criteria](../WORKFLOW.md#requirements-and-criteria)
