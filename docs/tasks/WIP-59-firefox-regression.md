# WIP-59 — Exercise the dashboard in isolated Firefox

Use the [optional Firefox regression](../INSTALL.md#isolated-firefox-regression) with the built binary, embedded translator and synthetic sessions.

See the [verification guide](WIP-65-verification.md) for the full runner and [focused Firefox cases](../INSTALL.md#isolated-firefox-regression).

## Acceptance criteria

- Run in a private network namespace with disposable XDG directories. Stop the fixture service and remove temporary data. Keep browser dependencies outside the normal Go build.
- Check wide and narrow pages, focus, live updates, translation and deletion. Keep a visible older activity entry within one CSS pixel during and after five rapid updates.
- Show approval only for pending plans. Verify that linked corrections preserve approval and an ambiguous draft requires a decision. Confirm delivery progress and live timers in Tasks.

[Implementation plan](../TASKS.md) · [Tabler dashboard](WIP-57-tabler-dashboard.md) · [Worktree delivery](WIP-58-worktree-delivery.md)
