# wip — Work in progress

See the [technology stack](docs/STACK.md), [workflow](docs/WORKFLOW.md) and [implementation plan](docs/TASKS.md) for the first release.

## Original proposal

The goal is to help an agent resume a feature without reading the whole plan or the previous conversation. The examples below use the provisional command name `work`. The current design uses `wip`, stores state in SQLite and includes an optional local dashboard.

### Why this might help

In Ader's link navigation feature, verification history accounted for 18,076 of the 31,400 bytes in `currentwork.md`. A worker picking up one task needed the goal, the applicable constraints, the task itself and the last verified state. Most of the history mattered only when investigating a failure.

Keep the full plan easy for a person to read and approve. Let a worker ask for progressively more detail.

### Proposed interaction

```text
$ work next
Link navigation · 2/5 tasks complete
#3 Preserve link selection across resize
Details available via work show 3

$ work show 3
#3 Preserve link selection across resize

Select the second of two links with the same target. Resize the terminal.
- If the selected occurrence stays visible, keep it selected and
  recompute its position among the visible links.
- If it leaves the spread, close the preview and clear the selection.
- Check the highlight and counter through the reader UI.
```

| Command | Result |
| --- | --- |
| `work status` | Goal, stage, progress, last verified state and blockers |
| `work list` | One line per task with its stable ID, status and summary |
| `work next` | Next action, including a pending approval, check or review |
| `work show 3` | Task details, relevant shared requirements, examples and acceptance criteria |
| `work done 3` | Record completion and the checks that passed on the tested source |
| `work history 3` | Changes, checks and review findings for task 3 |
| `work history` | Chronological history for the whole feature |
| `work preview` | Render the full current plan as local HTML for approval |

### Behavior worth preserving

- Keep task IDs stable when inserting corrections or reordering work.
- Make `next` read-only. Repeating it should give the same answer until the state changes. After the last task, surface outstanding verification or review before declaring the feature complete.
- Tie check results to a checkout, starting revision and source digest. Detect stale results before accepting completion. Editing the plan alone should leave the source digest unchanged.
- Record transitions automatically. Keep routine output short and show history only on request. Link to detailed evidence when a failure or replay warrants it.
- Keep one authoritative representation of the current plan. A preview should show the exact requirements awaiting approval.

### A small first experiment

Start with a local Go CLI over the existing Markdown plan. Try `status`, `list`, `next` and `show` first. Reuse the existing HTML preview. Compare this with the [current shell queries](../skills/docs/cli-tools.md#compact-handoff-checks) on a few real features.

Give a fresh worker just the checkout and plan location. Check whether it can identify the next action, recover the right acceptance criteria and recognize a pending review. Measure how much text it reads and how often it needs the full plan.

If the experiment helps, add completion and automatic history. Consider SQLite if concurrent writers, dependencies or history queries justify it. In that design, generate Markdown and HTML from the database. A web interface could later support human review, comments and approval.

### Open questions

- How should a feature be identified across repositories, branches and temporary worktrees?
- How should manual Markdown edits affect task IDs, history and prior approval?
- Where should local history live, and what should survive cleanup of a worktree?
- What should happen if two workers try to complete the same task?
