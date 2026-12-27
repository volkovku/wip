# WIP-38 — Manage task examples and terminal mockups

P1 · Requires [WIP-19](WIP-19-requirements-and-criteria.md) and [WIP-32](WIP-32-plan-drafts.md).

The same dialog needs examples at the usual and minimum terminal widths. Let the agent change the narrow mockup independently and show both layouts to the owner before approval.

## Acceptance criteria

- Add `example-add <task_id> <text>`, `example-edit <id> <text>`, `example-delete <id>` and `example-list <task_id>` with matching `example.*` methods. Return a stable session-local example ID on creation. List IDs and text in insertion order. Editing one entry preserves the others and their order. Reject unknown IDs, missing tasks and blank entries.
- Preserve line breaks, indentation, repeated spaces and Unicode frame characters. Test two widths with a selected item and shortcut labels. Render layouts in a monospaced font in the preview and dashboard. Keep literal headings, checkboxes, markup and URLs inside the example inert.
- Preserve the existing single Examples section per task in Markdown and the text field in `task-show`. Read an existing free-form section as one entry. Verify that export and reimport preserve the boundaries and text of multiple entries, including fenced content. Removing the last entry clears the section.
- Check draft edits, approval, discard, task movement and restart. Keep the approved examples visible in `task-show` during drafting. An example-only edit requires plan approval and leaves completed tasks closed. It creates no criterion or required check.

[Implementation plan](../TASKS.md) · [Plan revisions](../WORKFLOW.md#plan-revisions) · [Agent queries](../WORKFLOW.md#agent-workflow) · [Storage boundary](../ARCHITECTURE.md#storage-boundary)
