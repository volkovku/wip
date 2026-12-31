# WIP-78 — Review a risky decision before the first full run

[Issue 5](https://github.com/volkovku/wip/issues/5) · [Review timing](WIP-66-review-timing.md) · [Early reviews and corrections](../WORKFLOW.md#early-reviews-and-corrections)

## Decision and acceptance

A plan producer can silently omit a dependency. A consumer that trusts the output could build on the wrong task order. Review the dependency once the producer passes its focused check. Hold the consumer until the reviewer approves the current source. For a low-risk change, explain why the full review can wait until after scheduled testing.

- The coordinator names one closed target, risk, approved behavior, public reproduction, source, focused evidence and held work. TDD stops at the verified checkpoint. A fresh reviewer checks the ordinary claim separately from the request and target.
- Restart preserves the attempt and next action. Clear fixes retain the revision, decision and original finding numbers. A failed check stays in history. A retry gets a new step. Ambiguous changes require a pause and fresh approval.
- A complete named batch run precedes repeat review. Fresh planned testing precedes full review. Only clean final approval on that source permits delivery.

## Reproduce the risk

From the repository root, run the isolated CLI checks. Each generated document starts a new session. The outer session tracks implementation, testing and reviews separately. The test uses a synthetic base and the SHA-256 of the generated Markdown as its digest. Snapshot paths are inert labels.

```sh
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
go test -count=1 -v ./cmd/wip -run '^TestEarlyReview(Prerequisite|Handoff|AmbiguousScope|Comparison)$'
go test -count=3 -v ./cmd/wip -run '^TestEarlyReviewComparison$'
```

The generated document starts with a goal, task 9 and task 3. The defective output ends after the task 3 heading. The repaired output adds the last two lines.

```markdown
# Goal
## Task 9 Prepare
## Task 3 Use
### Requires
- 9
```

After `plan-import --stdin`, `dependency-list 3 --json` returns an empty list for the defective document. The reviewer expects one open prerequisite, task 9. The corrected document meets that expectation. Reimporting a retained task can preserve an old dependency, so each probe uses a fresh plan.

The [handoff replay](../../cmd/wip/early_review_handoff_test.go) checks the focused pass, checkpoint, closed target 1 and ordinary claim on task 2. Both `task-start 3` and `task-done 3` identify the review event as the blocker. The test restarts during finding 2, retains a failed attempt and completes a fresh retry before finding 1. After the named batch run, stale requests and replies cannot release the consumer. Approval of the fresh request closes its marker. The coordinator then closes the ordinary claim. A separate ambiguous finding creates a paused draft. The test probes rejection after an attempted resume in its isolated session. In practice the coordinator stays paused for approval.

## Comparison

The [comparison](../../cmd/wip/early_review_comparison_test.go) runs the same producer, consumer, review probe and repair in both defective trials. The producer passes markup validation. The consumer reads the exported task. The fixture suite validates the plan and verifies that task 9 has no prerequisites. The reviewer checks task 3 independently and requests changes only when its required edge is missing. Both paths finish on the same repaired document. The clean control starts with that document.

- **Early** finds the missing edge before the first suite. A correction triggers a named batch run, then a repeat early review. The consumer runs once. Planned final testing and full review follow.
- **Final only** runs the consumer and planned suite before the first finding. The same repair triggers a named retest and a second full review.
- **Low risk** runs one planned suite and one full review without an early request or a correction.

Each row below gives three observations in run order, in microseconds. The clock starts immediately before the first implementation claim. The first actionable decision is the first accepted `changes_requested` reply. Clean time ends when the final approval is accepted with delivery. Missing means no actionable decision occurred.

| Path | First finding | Clean decision | Total review | Rounds | Planned suites | Correction suites |
| --- | --- | --- | --- | ---: | ---: | ---: |
| Early | 261916, 235376, 221821 | 971096, 957482, 897254 | 357282, 356616, 339307 | 3 | 1 | 1 |
| Final only | 386653, 364021, 376948 | 823153, 789792, 789157 | 224146, 218138, 208746 | 2 | 1 | 1 |
| Low risk | Missing | 387319, 359650, 401541 | 108805, 99649, 116168 | 1 | 1 | 0 |

Review time sums separate monotonic intervals from round setup through the decision reply, including CLI overhead. It excludes repair and testing while the ordinary claim remains held. The test counts actual fixture suite executions by trigger. The early batch leaves evidence in its checkpoint. The planned run creates a later `session-verify` event. The final correction run records a fresh session report. Each invocation counts once.

In these runs the early path reached the first finding 141572 µs sooner by median, took 167690 µs longer to reach clean approval and added 138478 µs of review time. It added one review round. Both defective paths ran two fixture suites. The consumer does no expensive work, so the example measures no avoided rework. The trials ran on a shared machine with concurrent workloads. They model CLI coordination and scripted decisions. Actual reviewer time, repository verification and delivery costs are outside the measurement.

[Implementation plan](../TASKS.md) · [Worker handoff](../WORKFLOW.md#worker-handoff) · [Review tasks](../WORKFLOW.md#review-tasks)
