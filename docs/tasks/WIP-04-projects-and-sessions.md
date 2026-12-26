# WIP-04 — Register projects and sessions

Add project creation, checkout registration, session start, lookup and listing. Persist the goal, starting revision and both IDs. Introduce compact text and JSON responses.

## Acceptance criteria

- Create two worktrees for one project and a separate project with the same display name. Resolve each session without relying on the current directory or branch.
- Restart the service, remove one worktree and confirm its history is readable. Flag the missing checkout before running further checks.

[Implementation plan](../TASKS.md) · [Identity and time](../WORKFLOW.md#identity-and-time) · [Agent workflow](../WORKFLOW.md#agent-workflow)
