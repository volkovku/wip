# WIP-36 — Edit the plan goal and description

P0 · Requires [WIP-17](WIP-17-task-editing.md) and [WIP-32](WIP-32-plan-drafts.md).

An issue asks for better navigation. During discovery the owner narrows the goal to preserving link selection on resize. Let the agent record the agreed goal and scope before adding tasks, while keeping the original issue available.

## Acceptance criteria

- Add `plan-edit` and `plan.edit` with optional `--goal` and `--description` fields. Require at least one field. With no plan, allow an explicit goal to create revision 1 with no tasks. Verify that the first `task-add` preserves this goal and description. Keep the existing issue-based initialization when `task-add` comes first.
- Accept a nonblank single-line goal and a multiline description. Preserve omitted fields and allow `--description=` to clear the description. Map the description to the existing body under the goal heading. Reject input that would introduce a task or change another section on export and reimport.
- Keep the original issue in `session-status`. Check the proposed goal and description in the preview, dashboard and export. After approval, show the agreed goal in `session-next`. A change to these fields alone preserves completed tasks, their IDs and dependencies.
- Test partial edits, invalid input, draft rejection, discard and approval after restart. Verify that the approved workflow stays on the prior revision until the owner approves the new one. Check that the numbered preview of the earlier revision remains unchanged.

[Implementation plan](../TASKS.md) · [Plan revisions](../WORKFLOW.md#plan-revisions) · [Task editing](../WORKFLOW.md#task-editing-and-dependencies) · [Session identity](../ARCHITECTURE.md#session-identity)
