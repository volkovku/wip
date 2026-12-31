# WIP-77 — Reuse source checks for equivalent deliveries

[Issue 4](https://github.com/volkovku/wip/issues/4) · [Task list](../TASKS.md) · [Delivery order](../WORKFLOW.md#worktree-delivery) · [Verification](../../AGENTS.md#destination-verification)

## Acceptance criteria

- Stop on stale, incomplete or superseded source evidence, a reopened task, a wrong attempt or any mismatch in the reviewed or transferred file sets. Reconcile the transfer first. A changed reviewed source requires fresh checks and independent review.
- Default to full verification. Permit reduction only on proven equivalent inputs with project and approved plan permission, any required consent and no overriding full requirement. Reference each skipped result by its exact source pass.
- Rebuild and launch in isolation, rerun affected checks and verify source identity and inputs again. A failure prevents successful delivery. Preserve the attempt and start a fresh timed retry.

## Retain source evidence

Use private directories outside the checkouts. From the source Git root prepare the [runtime and browser dependencies](../INSTALL.md#build-and-start). Use Bash, GNU tar and coreutils, jq 1.7+, Git and Bubblewrap. Keep the same environment for comparisons. Set `WIP_FIREFOX` to the actual Firefox executable beside `libxul.so` if PATH selects a launcher. For example, on Fedora use `export WIP_FIREFOX=/usr/lib64/firefox/firefox`. Never save raw environment values or secrets.

```bash
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
private=$(mktemp -d /var/tmp/wip-inputs.XXXXXX)
bash scripts/delivery-inputs.sh ../skills > "$private/verified.json"
bash scripts/verify.sh
# Set logs to the absolute directory printed by this successful run.
bash scripts/delivery-inputs.sh ../skills > "$private/after.json"
cmp "$private/verified.json" "$private/after.json"
bash scripts/delivery-result.sh "$logs" "$private/verified.json"
```

Omit `../skills` from both captures for wip alone. Verify the [eight statuses and coverage](WIP-65-verification.md#run-all-checks) and unchanged source before reporting. Include the exact log directory and the printed `delivery-result:…` as separate strings in the full check's `session-verify` evidence. The checksum binds the input capture and all eight original command and status files. Retain the capture, logs, event ID and original snapshot set. A changed input during testing needs investigation and fresh checks. A failed probe marks its input unknown and requires full verification. Compare all remaining identities before and after the full run too. A change to any known identity blocks success.

## Prepare the handoff

The coordinator confirms the independent clean decision and successful **Apply changes**. The assigned tester checks the [current delivery and source](../WORKFLOW.md#session-context), starts **Destination testing** and confirms its actor and step. Use the private request below with real selectors. Use the exact destination label from the review. Verify both paths and their branches against that label and the handoff. Retain the reviewed source roots, canonical destination roots, verified snapshots and full fixed identifiers. Use only the first entry for a single checkout, with its individual digest as `source_digest`.

```json
{
  "session_id":"SESSION_UUID", "revision":2,
  "review_id":90, "review_evidence":"independent review record 90",
  "destination":"release pair", "apply_id":8, "apply_step":104,
  "testing_id":9, "step_id":105, "source_digest":"COMBINED_DIGEST",
  "checkouts":[
    {"name":"wip","source":"/src/wip","destination":"/release/wip",
     "snapshot":"/private/snapshot-a","base":"BASE_A","digest":"DIGEST_A"},
    {"name":"skills","source":"/src/skills","destination":"/release/skills",
     "snapshot":"/private/snapshot-b","base":"BASE_B","digest":"DIGEST_B"}
  ]
}
```

Use `{}` as the policy for a full run. To request reduction, inspect the approved revision and all applicable project rules. Record the permission, any required user decision and an input comparison in private evidence. The worker attests to these facts. Scripts cannot determine the meaning of prose or prove reviewer independence. The following example permits reduction only for this pair and review.

```json
{
  "session_id":"SESSION_UUID", "revision":2, "review_id":90,
  "source_digest":"COMBINED_DIGEST",
  "project":"allow", "plan":"allow", "consent":"granted", "full_required":false,
  "authorization_ref":"AGENTS.md, revision 2 delivery clause, user decision 32",
  "inspection_ref":"/private/input-comparison",
  "full_check":{"name":"Full verification","event_id":76}
}
```

Use `not-required` for consent only when no separate decision is needed. A project, plan or user requirement for full coverage wins. Set `full_required` to true for any full mandate, including shared layout changes requiring all browser widths. Keep fixture authorization out of live handoffs.

- Compare the source capture with current source and destination. The probe checks the ignored runtime, Go module resolution and integrity, tool and browser versions and binaries, Node modules, verification scripts and selected environment overrides. Extra ignored files, workspace or replacement modules, incomplete captures, different flags or unresolved identities require full verification.
- In the inspection record confirm the exact original selection, build tags, flags and configuration. Inspect generated files, compiler and browser dependencies including symlink targets, any additional environment overrides, Git configuration, build metadata and the effects of different working directories. Cover the companion checkout and external inputs. Document how each difference was excluded from verification inputs. For unknown or relevant differences run the full suite.

## Run at the destination

From the delivered wip root use the verified skills checkout. Supply the actual CLI and absolute private paths. For full verification without saved input evidence use a policy containing `{}` and `/dev/null` for the two unavailable evidence paths. To serialize full suites, set `WIP_VERIFY_LOCK` to the shared lock path.

```bash
bash scripts/delivery.sh ../skills "$(command -v wip)" "$request" "$policy" \
  "$logs" "$private/verified.json"
```

The runner invokes the companion `scripts/delivery-source.sh` before and after the checks. It requires the current clean review, successful transfer, active testing step and complete passing session checks. The guard checks each HEAD, unstaged index, snapshot, digest and actual file set including untracked additions, removals, modes and link targets. On omitted or truncated evidence stop and use the [full queries](../WORKFLOW.md#session-context). The app only stores reports.

On matching sources, `scripts/delivery-policy.sh` validates the selected full-check event against history, original log directory and checksum. Missing permission or uncertain inputs trigger the unchanged `bash scripts/verify.sh`. Both paths also run a fresh release build, [isolated CLI smoke](../../scripts/delivery-smoke.sh), focused Go tests, Firefox approval, documentation and any transferred skills suite. Check help, offline failure without implicit startup, loopback startup, empty project list, shutdown and stopped state. Firefox must submit answers, show the replacement proposal still pending, then release it only on explicit approval. Run every other required launch and regression before closing the step. Repeat the comparisons after additional work.

Inspect `status`, `before/decision`, `after/decision`, per-command times and logs in the private directory printed by the runner. Require zero exit, matching comparisons including Git statuses and whitespace checks, and `PASS destination checks`. Record the actual observations in [checkpoint](../WORKFLOW.md#session-checkpoints) `check_refs`. For example, these illustrative entries refer to one event and six separate original result files.

```json
[
  "Destination testing 105, review 90, reduced. Permission 32, /private/input-comparison, /private/run/before/decision.",
  "Reused Full verification event 76 passed. Original /private/source/{go,race,vet,firefox,offline,embedded}.status each 0. No new reports for these results.",
  "Fresh 10:11:00–10:12:07 UTC. Build and isolated CLI passed. Offline remained stopped. Startup, listing and shutdown passed. Focused Go, Firefox answers and approval, docs and skills passed. Individual times and logs in /private/run. Both source sets and inputs matched again."
]
```

On failure keep the printed directory, record the actual outcome and diagnose before another step. A stale attempt can only close unsuccessfully. Follow [WIP-58](WIP-58-worktree-delivery.md) before session finish.

## Verify the procedure

Run `go test -count=1 ./scripts/...`, `go test ./cmd/wip -run 'Delivery|VerifiedCheckpoint|ReviewTaskReturnedSource|TestOfflineCommands'` and `bash tests/scripts/run.sh` in skills for the companion fixtures. These cover the full veto, stale reports, changed inputs, transfer drift, failed launch, retry and source edits during testing. For a timing comparison use the same verified pair, tools, load and flags. Compare the full verification interval with a private equivalent delivery using the measured pass. Label synthetic authorization and record start and end times, load, commands and the actual decision. A comparison cannot replace a required live run.
