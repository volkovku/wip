# WIP-64 — Manage sessions on Projects and show actual work time

## Acceptance criteria

- Show the same colored stage on Projects and the session overview. A finished session takes precedence over a pause. Otherwise, use the latest plan decision, including drafts. Discarding a draft restores the approved stage.
- Show actual work time across both pages. Count overlapping work once and exclude interruptions. For example, 90 seconds of work, a five-minute pause and another 30 seconds give `2m 00s`.
- Let users select visible sessions across projects and approve pending revisions or confirm deletion, individually or together. Bind both actions to the displayed sessions and reject stale requests. For example, approving a pending draft and selecting an open session with no plan gives `1 approved, 1 skipped`.
- Review all selected sessions together. A change to one session or its command log requires another confirmation. A missing session or a failed deletion leaves the other sessions intact.
- Exercise both pages with isolated Firefox and synthetic sessions. Check selection, tooltips, keyboard focus, live reordering, timers, cancellation, stale confirmations, project counts and open tabs. Include widths of 1920, 1440, 375 and 320 CSS pixels and the existing Activity and Full plan flows.

[Human workflow](../WORKFLOW.md#human-workflow) · [Isolated Firefox regression](../INSTALL.md#isolated-firefox-regression)

[Implementation plan](../TASKS.md)
