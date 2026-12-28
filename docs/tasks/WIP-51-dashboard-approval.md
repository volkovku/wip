# WIP-51 — Approve a plan in the dashboard and wait for approval in the CLI

Let a user approve the plan they are reading while Codex waits in one CLI process. Codex shares the numbered **Full plan** link and runs the following command for that exact revision.

```sh
wip plan-wait --session-id "$session_id" --revision "$revision" --json
```

## Acceptance criteria

- Offer **Approve plan** on the dashboard for the displayed initial plan or draft. Show the session and revision. Require an explicit action and apply the [browser access rules](../ARCHITECTURE.md#browser-access). Viewing, refreshing or translating the plan leaves its decision unchanged. Approval applies to the stored original.
- Use the same validation, atomic activation and history as `plan-approve`. Reject stale pages and competing decisions without approving a different revision. A double click records at most one approval. Update the dashboard and `session-next` after commit.
- Add the read-only `plan-wait` command and authenticated `plan.wait` RPC. Require both selectors. Keep the process running with stdout open and empty while the decision is pending. Wait beyond the ordinary CLI and RPC timeouts without busy polling or holding a database transaction. Other commands must remain responsive.
- Return immediately if approval is already recorded and still active. Otherwise wake on the committed decision, including one made while the wait starts. Exit zero only for approval of the selected revision. Print one result with the session UUID, revision and decision, as a single JSON object with `--json`. Keep diagnostics on stderr.
- Distinguish rejection, discard, supersession and session removal from approval. Exit nonzero with a clear reason and include any rejection feedback. An interruption or connection failure must never grant approval. Allow a fresh wait to recover the stored outcome after a restart.
- Test the browser and CLI together with isolated sessions. Wait with empty stdout for more than ten seconds, approve the same revision in another session, then approve the target in its dashboard. Verify that only the target approval releases the waiter successfully. Cover multiple waiters, cancellation and an edit during the wait. Document how Codex checks the result and resumes via `session-next` without submitting a second approval.

[Implementation plan](../TASKS.md) · [Plan approval](WIP-07-plan-approval.md) · [Drafts](WIP-32-plan-drafts.md) · [Plan revisions](../WORKFLOW.md#plan-revisions) · [Human workflow](../WORKFLOW.md#human-workflow)
