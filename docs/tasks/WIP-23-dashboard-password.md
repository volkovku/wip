# WIP-23 — Manage the dashboard password locally

Let the owner set, replace, inspect and clear dashboard protection offline. Use the same user and configuration as the server. Keep the [dashboard](WIP-09-web-dashboard.md) on the loopback listener with HTTP Basic user `wip` and separate signed RPC credentials.

## Acceptance criteria

- Run `password-set` with hidden confirmation on a terminal or use `--stdin` with one redirected line. Accept 1–4096 bytes of nonblank UTF-8 without controls. Preserve spaces. Exclude one optional LF or CRLF from the byte count. Check that mismatch, cancellation, extra lines and overflow preserve the old setting and restore the terminal.
- Verify that `password-status` reports the next startup setting and `password-clear` removes the file immediately, including on repeated calls. Check help, the JSON `enabled` boolean, exit codes and diagnostics without credentials. Verify that all three commands work without service discovery, RPC, SQLite or session activity.
- Require an absolute configuration root and a safe owner-controlled directory. Refuse symlinks, foreign ownership, nonregular files, group or other file permissions and unsafe directory writes. Verify private atomic replacement and cleanup on failed writes.
- Store a single [Argon2id verifier](../ARCHITECTURE.md#browser-access) with a fresh salt on each set. Reject legacy plaintext, malformed records and unsupported parameters at startup and status. Replace a private legacy file only on explicit set.
- Check browser access, assets, live events and signed RPC with an isolated server. Exercise overlapping requests and cancellation. Verify that a repeat start keeps the running policy and that stop followed by start applies replacement or clear. Without a file, anyone who can reach the loopback port can read the dashboard.

[Implementation plan](../TASKS.md) · [Password commands](../WORKFLOW.md#dashboard-password) · [Browser workflow](../WORKFLOW.md#human-workflow)
