# WIP-44 — Translate a dashboard goal on request

Add **Original** and **Русский** to Full plan. Explain the transfer before selection. Preserve the [browser access rules](../ARCHITECTURE.md#browser-access).

## Acceptance criteria

- Open and refresh a synthetic plan with the goal “Hello world”. Confirm no provider calls before selection. Select Russian and verify the machine translation “Привет, мир”. Restore the original.
- Require the exact local origin, a numbered revision and an empty request body. Reject unauthorized requests, foreign origins, invalid selectors, redirects and client-supplied payloads.
- Check the fixed HTTPS destination and the outgoing form with a controlled HTTP transport. Keep credentials and session metadata local. Escape translated markup and preserve the offline preview.

[Implementation plan](../TASKS.md) · [Browser workflow](../WORKFLOW.md#read-a-plan-in-russian)
