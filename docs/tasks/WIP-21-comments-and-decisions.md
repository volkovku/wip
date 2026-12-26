# WIP-21 — Record comments and decisions

Implement `comment-add` and `decision-add` for a session or an individual task. Store the actor, timestamp, text, scope and optional decision rationale.

## Acceptance criteria

- Record one session comment and two task decisions. Verify the session timeline includes all three in order and each task history shows only its entries.
- Preserve earlier decisions when recording a correction. Keep routine replies compact and show the full text in history and the dashboard.
- Reject blank text and unknown tasks. Adding a note leaves approval, task status and the plan revision unchanged. Treat any supplied links or commands as text.

[Implementation plan](../TASKS.md) · [Steps and notes](../WORKFLOW.md#steps-and-notes)
