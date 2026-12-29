# WIP-67 — Collect answers on the plan page before approval

Use one session for the preliminary discussion and the final approved plan. Each question round has its own revision.

## Question format

```markdown
# Settings
Choose storage before migrating.

## Question 1 Where should settings live?
- [recommended] SQLite
- JSON file

## Question 7 Move existing data?
- Yes
- No
```

- Use 1 to 20 shared question headings before any tasks. Tasks are optional for a question round. Question IDs are unique positive decimal integers up to 9007199254740991. The prompt is a single nonblank line of at most 1024 UTF-8 bytes.
- Write 2 to 10 choices per question, one `- ` item per line. Each label is nonblank and at most 512 UTF-8 bytes. Put `[recommended] ` before at most one label. Option IDs start at 1 in list order. The form adds Other automatically.
- The 1 MiB plan limit and existing text and response limits apply. Validate with `plan-validate` before and after import. A question revision has status `questions`. Export and reimport keep the questions and create a fresh round.

## Submission

Submit one option ID or custom text per question. Other accepts nonblank text up to 2048 UTF-8 bytes. The entire JSON request may contain up to 64 KiB. See [the agent workflow](../WORKFLOW.md#ask-questions-before-approval).

## Acceptance criteria

- Preserve the approved plan, tasks, checks and progress during a question draft. Block approval of every question revision. Require a separate plan and explicit approval before starting work.
- Accept one complete answer set for the displayed revision. Preserve it across restarts, expose it to waiting agents and keep earlier responses readable.
- Give keyboard and pointer users explicit choices, optional recommendations and a custom answer. Keep original IDs under translation and render submitted values as inert text.
- Surface both stages in Projects and Session. Preserve selection, focus, elapsed work and ordinary actions across live updates. Skip questions during bulk approval.
- Exercise multiple rounds, interruption, recovery and approval through the isolated CLI and dashboard. Verify the companion agent workflow.

[Implementation plan](../TASKS.md) · [Plan revisions](../WORKFLOW.md#plan-revisions)
