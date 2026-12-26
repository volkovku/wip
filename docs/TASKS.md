# wip implementation plan

Build a local Go application that lets an agent resume a session and a person follow it in a browser. See the [technology stack](STACK.md) for library choices and the [workflow](WORKFLOW.md) for commands, data model and decision rules.

Work through the milestones in order. Open a task for its description and acceptance criteria. Mark it complete here after verifying those criteria.

## 1. Start a session and find it again

- [ ] [WIP-01 — Set up the Go executable](tasks/WIP-01-go-executable.md)
- [ ] [WIP-02 — Create the local SQLite store](tasks/WIP-02-sqlite-store.md)
- [ ] [WIP-03 — Run one optional dashboard server per machine](tasks/WIP-03-local-service.md)
- [ ] [WIP-04 — Register projects and sessions](tasks/WIP-04-projects-and-sessions.md)

## 2. Give the agent a short answer and the user a full view

- [ ] [WIP-05 — Record steps and transitions](tasks/WIP-05-step-tracking.md)
- [ ] [WIP-06 — Store revisioned plans](tasks/WIP-06-plan-revisions.md)
- [ ] [WIP-07 — Bind approval to the plan](tasks/WIP-07-plan-approval.md)
- [ ] [WIP-08 — Implement agent queries](tasks/WIP-08-agent-queries.md)
- [ ] [WIP-09 — Show progress in a local browser](tasks/WIP-09-web-dashboard.md)

## 3. Finish work with evidence

- [ ] [WIP-10 — Claim, hand off and resume tasks](tasks/WIP-10-task-handoff.md)
- [ ] [WIP-11 — Capture checks against the tested source](tasks/WIP-11-source-verification.md)
- [ ] [WIP-12 — Complete a task atomically](tasks/WIP-12-task-completion.md)
- [ ] [WIP-13 — Verify and review the whole session](tasks/WIP-13-session-review.md)

## 4. Validate the first release

- [ ] [WIP-14 — Measure a fresh agent's ability to resume](tasks/WIP-14-resume-benchmark.md)
- [ ] [WIP-15 — Document and test a clean installation](tasks/WIP-15-installation-guide.md)
