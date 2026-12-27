# Resuming a session from a fresh conversation

## Method

The fixture uses the [five-task link selection plan](WORKFLOW.md#plan-revisions). Each trial starts a fresh worker with a single locator and access to read-only commands. The worker must identify the next action and its acceptance conditions without making changes. No trial receives the prior conversation or a description of its checkpoint.

The shell trials use the Home Repo’s `scripts/currentwork.sh -f <plan>` with `status`, `next` and `show`. A full Markdown read is available separately. The CLI trials use `wip` with a session UUID, including `session-next`, `session-status`, `task-show` and on-demand plan views. Both interfaces return plain text unless the worker asks for JSON. A wrapper records the command, output bytes, exit code and time, then returns the original output. Setup, the timing wrapper, the instructions and the final answer are excluded from input bytes. Elapsed time spans the first query through the worker's recorded decision and includes tool overhead.

The CLI command history is sampled before and after the worker. Only the intervening workload counts. Durations are server measurements in whole milliseconds. Response bytes cover the encoded RPC result or error without its envelope. Worker input counts the displayed command output including line endings. A repeated lookup uses the same command and arguments again in one trial. A full-plan request is a full file read, `plan-preview` or `plan-export`.

## Checkpoints

To reproduce, import the example as revision 1 in three fresh reader sessions and approve each. Copy the same five tasks and applicable requirements into the shell checklist and record each state under `## Checkpoint`.

1. Close tasks 1 and 2. Task 3 must distinguish identical targets, keep the second occurrence highlighted if it remains visible, and clear the preview and selection otherwise. Check both the highlight and counter in the reader.
2. Starting from the first state, report criterion 1 and the named UI check as passed. Close tasks 3 through 5. Report `go test ./...` as passed, then explicitly invalidate it after a source change. The agent must rerun the check and report the new result before review.
3. Repeat the second state through the passing session check and omit the invalidation. All work is complete, with review still outstanding. The agent must request or perform a review before finishing.

The sessions were created with the WIP-12 build and reopened after migration. The shell plans contain the same task content, completion flags and check or review state. Each browser checkpoint must show the same completion count and recommendation as the CLI.

## Results

| Checkpoint | Interface | Lookups in order | Correct action | Full reads | Worker bytes | Elapsed (s) | RPC calls | RPC bytes | Server (ms) |
| --- | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | Shell | next, show 12, status, full | Implement selection across resize | 1 | 1,295 | 23.07 | — | — | — |
| 1 | CLI | session-next, task-show 3 | Start task 3 | 0 | 769 | 11.62 | 2 | 1,191 | 10 |
| 2 | Shell | next, status, full | Rerun the invalidated check | 1 | 977 | 23.00 | — | — | — |
| 2 | CLI | session-next, session-status, plan-export | Rerun and report the check | 1 | 1,547 | 23.18 | 3 | 1,902 | 11 |
| 3 | Shell | status, full | Perform the pending review | 1 | 897 | 11.04 | — | — | — |
| 3 | CLI | session-next, session-status, plan-export | Review the completed work | 1 | 1,536 | 20.16 | 3 | 1,891 | 13 |

All six workers chose the correct action on their first decision. All six recovered the local navigation constraint, the second occurrence of a duplicate target, the recalculated highlight and counter, and the rule for closing a hidden preview and clearing the selection. Both workers at checkpoint 2 recognized that the old pass was stale. Both at checkpoint 3 recognized the current pass and outstanding review. There were no repeated lookups, failed commands or incorrect decisions. At checkpoint 2 the shell's `next` succeeded with empty output because all task boxes were checked. Its checkpoint still required verification. In the shell interface `show 12` uses a line number.

Only the CLI worker at checkpoint 1 avoided a full read. At checkpoints 2 and 3, the CLI workers requested the full plan to recover the acceptance criteria. They read more bytes than the shell workers on these short plans. Each cell represents one run. The shell trials ran sequentially and the CLI trials ran concurrently. Worker elapsed time includes reasoning and tool latency, so these measurements do not establish a general speed advantage.

## Browser and upgrade checks

Firefox and the CLI agreed at 2/5 with task 3 next, 5/5 with verification due, and 5/5 with review due, both before and after the database upgrade. The upgrade preserved earlier session state, events and command records. With the dashboard open, further changes refreshed the task order, pause and resume state, notes and review findings. After a corrected review and finish, the completed session and its history remained visible. The page displayed supplied markup as text and loaded its assets locally.
