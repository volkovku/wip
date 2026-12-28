# WIP-54 — Show newest entries first and paginate Timeline, Commands and Steps

Let readers see the most recent activity as soon as they open any of the three dashboard tabs. Extend the [Steps tab](WIP-53-steps-tab.md) with the same ordering and page controls as **Timeline** and **Commands**.

## Acceptance criteria

- Apply the task filter first, then sort the full matching set by descending event ID for **Timeline**, invocation ID for **Commands** and step ID for **Steps**. Page 1 starts with the newest record. Keep CLI history and exports unchanged.
- Default to **50** entries per page. Offer exactly **20, 50, 100, 250, 500** in a page size selector. Put the selector, navigation and visible range with total count above the list so readers can change pages without scrolling to the bottom.
- Preserve the selected page size and task filter across tabs. Start at page 1 when changing the tab, filter or page size. Preserve the current view on reload and browser navigation. Keep command summaries based on all matching calls.
- Show new entries at the top of page 1 on live updates. Keep readers on older pages at their current position as new records arrive. Avoid duplicate or skipped entries across page boundaries.
- Test all three tabs with empty results, exactly one full page and a partial last page. With 121 matching IDs from 1 through 121 and the default size, verify pages 121–72, 71–22 and 21–1. Check all five sizes, tied timestamps, task filtering and disabled navigation at both ends.

[Implementation plan](../TASKS.md) · [Human workflow](../WORKFLOW.md#human-workflow) · [Retrospective analysis](../WORKFLOW.md#retrospective-analysis)
