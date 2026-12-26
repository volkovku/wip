# WIP-04 — Store a session with agent-supplied metadata

Implement `wip session-start --project-id <project_id> --issue <prompt|url|file> --branch <name> --working-tree <label>` through `session.start`. Find or create the project by the exact supplied ID. Generate the session ID with Go's `uuid` package. Add `wip session-status --session-id <session_id>` through `session.status`.

## Acceptance criteria

- Exercise prompt, URL and explicit file inputs. Preserve the issue, branch, worktree label and UTC start time. Read explicit files on the client and store their contents.
- Reject missing flags or an unreadable explicit issue file without creating partial records. Accept unreachable URLs and nonexistent worktree paths. Test with Git unavailable and assert that no external lookup occurs.
- Reject missing or blank `project_id` in direct RPC requests as well as CLI calls. Neither failure creates a project or session.
- Verify that the [session creation alias](../ARCHITECTURE.md#http-json-rpc) uses the same required flags and sends the same `session.start` parameters as `session-start`.
- Group sessions under the same supplied project ID across different worktrees. Keep different project IDs separate even when branch and worktree match.
- Verify that every successful start returns a fresh bare session UUID on stdout. With `--json`, verify the result includes that UUID and the unchanged project ID.
- Use the returned ID after a server restart. Reject missing, malformed and unknown IDs. Confirm status and history remain available regardless of external file or branch changes.

[Implementation plan](../TASKS.md) · [Session identity](../ARCHITECTURE.md#session-identity) · [Agent workflow](../WORKFLOW.md#agent-workflow)
