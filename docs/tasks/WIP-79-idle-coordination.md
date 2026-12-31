# WIP-79 — Reduce idle polling while workers run

Use an interruptible wait during a [worker handoff](../WORKFLOW.md#worker-handoff). Keep scheduling and notifications in the coordinator. Preserve each ownership, evidence and approval check.

## Acceptance criteria

- Wake on a worker transition or user input. An empty deadline only resumes the wait. Bound any timed fallback and reset it on a genuine transition.
- Accept one response per current transition. Preserve recorded results across interruption, prevent stale attempts from advancing work and confirm a stopped owner before release.
- On a matched quiet interval cut empty wake-ups by at least half without delaying the next action. Count repeated reads and simulated dispatches independently.
- Keep one approval or answer waiter per session, numeric revision and mode. Recover a confirmed ended waiter from the recorded state. An answer requires a revised plan.

## Verification

Run the isolated tests and documentation checks from the repository root. Run the companion scripts from the skills checkout.

```sh
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
go test -count=1 -v ./cmd/wip -run 'Test(IdleCoordinator|WorkerHandoff|PlanWaitInterruptedAndReplaced|PlanWaitShutdownRecovery|AnswerWaitRecovery|AnswerWaitCancellation)$'
bash scripts/check-docs.sh
```

`TestIdleCoordinator` uses one isolated server and a fresh session per trial. The test host controls delivery and deadlines on a virtual clock. Each trial starts an approved testing task with two pending checks. In the quiet comparison the worker reports **Pages** at 300 seconds. The first action on delivery verifies the recorded result. A deadline tied with delivery loses.

| Strategy | Empty wakes before delivery | Repeated context reads | Simulated requests through delivery | Delay to next action |
| --- | ---: | ---: | ---: | ---: |
| Fixed 60 seconds | 4 | 4 | 5 | 0 s |
| Events | 0 | 0 | 1 | 0 s |
| Timed fallback | 2 | 0 | 1 | 0 s |

The comparison models a fixed loop that requests a status read on each empty return. Each strategy dispatches once on accepted progress. The test counts dispatches at the callback and reads from [command history](../WORKFLOW.md#retrospective-analysis) between setup and the worker report. Retrospective queries are excluded. The times and model requests are simulated. The CLI history is real for these temporary sessions. The results describe this fixture alone.

The duplicate progress at 305 seconds has no effect. A blocker arrives at 315. The stopped worker's handoff retains **Pages** and the replacement claims a new step for **Layout**. A delayed completion from the old attempt arrives at 390. Only the current completion at 1015 advances to review. Its duplicate at 1016 has no effect. The fallback wakes at 60 and 180, then at 375, 495, 735 and 975 after reset. The history contains exactly two claims, one interrupted step, one pass per check and one task closure.

Separate event and fallback trials deliver user input at 17 seconds while the tester holds a live claim. The coordinator responds immediately without polling or writing. The claim and task version stay intact. The same worker reports **Pages** at 18 seconds and the coordinator accepts it once.

The decision tests exercise interruption, server shutdown, revision replacement and [answer recovery](../WORKFLOW.md#ask-questions-before-approval). A yielded waiter keeps its process handle. Before replacing an ended waiter, check the exact revision and stored outcome. A failed wait alone grants no decision.
