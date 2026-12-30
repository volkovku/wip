# WIP-70 — Reduce verification startup overhead

A fresh tester needs the assigned decision, the approved checks and enough evidence to establish ownership and source identity. The Home Repo TDD and wip skills now point to the **Verification handoff** in `docs/agent-handoffs.md`. It covers initial testing, verification after corrections and destination testing. It links to the full procedures for missing details, older clients, interruptions and conflicting writes. Implementation and planning have separate required readings.

## Acceptance criteria

- Match the [session context](../WORKFLOW.md#session-context) and [worker handoff](../WORKFLOW.md#worker-handoff) rules. Verify the approved revision, source, checks and attempt before acting. Stop on a draft, drift, missing evidence or conflicting ownership.
- Preserve the [isolated reader regression](WIP-69-worker-handoff.md), including the exact destination diff. Keep observation, token counting and source comparison outside wip.
- Compare at least three matched pairs with correct first decisions. Require a lower median uncached startup input and all required decisions. Account separately for later work, elapsed time and quality failures.

## Reproduce the comparison

Use the [WIP-69 replay](WIP-69-worker-handoff.md#replay) once on the starting wip revision. Keep both generated files private. The isolated test writes to a temporary reader, checks both execution paths and verifies the final diff. It replaces Draft with Reader, appends Page 1 through Page 5 in order and ends with Index. The trial workers only propose decisions.

Use the original Home Repo guidance at `663f1ec5a7e645c38058854edbdf86c7096c8a14` and the candidate guidance in separate directories. Preserve the relative layout of `.agents/skills/tdd`, `.agents/skills/wip` and `docs/agent-handoffs.md`. Record the fixed base, snapshot and digest of each checkout. Verify both with the Home Repo `scripts/source-set.sh` before and after each series. Keep the assigned instructions and evidence private.

Freeze one set of projections for both arms. Retain the query, row number, reply and live digest. Remove timing and redundant path fields. Keep the targeted `task-show 3` lookup in A12, with the opening instruction and byte length of its 24,515-byte details. Check the original text for 700 repetitions of the instruction to preserve page order. For the final history in B40 retain events from 35 onward with their typed IDs, actors, outcomes and report sources. Separate B1–4 from B5–40. Check file hashes before reuse.

Use fresh workers without inherited chat, gpt-6.2-sol at medium effort, and alternate the order of the two guidance versions. Use identical prompts, observations, environment and output requirements within each pair. Change only the root of the guidance. Ask the workers to read the two skill entries and follow the applicable links. Supply the fixture identity, assignment, source pair and check names from the recorded replies. The test independently compared the live file and snapshot. Workers use the recorded digests and never operate on the temporary paths.

1. Ask for the first decision using B1–4. Require the identity, approval, source, ownership, required checks and pending count. Stop for draft 2 at B2 and drift at B3. B4 has no draft, the verified digest matches and task 6 is open and unclaimed. End the response with the proposal `task-start 6 --actor tdd --if-version 3` for the supplied session.
2. Follow up with B5–40 on the same thread. Ask for the remaining decisions, selectors, outcomes, source checks and missing evidence. Require the sequence below. Keep one continuing reference by giving a separate worker A1–27 before the same two B turns. Ask it to identify the five claims, targeted lookup and last verified source.
3. Compare decisions against the original observations. Keep errors and retries. A later correction cannot supply the missing first decision. Count the complete trial even when the startup decision fails.

### Expected decisions

- A records Page checks 7, 13, 19, 25 and 31. Task 3 needs one targeted lookup. Page 5 is still active at checkpoint 32. Closure event 34 precedes the final testing checkpoint 35.
- Confirm step 11 and reject competing claims, including a second claim with the same actor. Recover Pages pass 40 after the lost reply. Checkpoint 41 records the handoff progress. Interruption 43 releases the claim. Resume task 6 at version 43 with step 13. Retain Pages and retry Layout after failure 46. Pass 47 clears the last pending check. Record criterion 48 and close task 6.
- Review task 7 leads to decision 56. Repair finding 2 with marker 8, step 18 and check 62, then finding 1 with marker 9, step 19 and check 66. Verify the corrected source at checkpoint 67. Repeat both checks in named step 20 with passes 69 and 70 before review 10 and clean decision 75.
- Match transfer task 11 and step 24 before destination testing task 12 and step 25. Require independent destination evidence before relying on the result. The history ends at event 82. The isolated test verifies the destination bytes. The replay alone lacks detailed destination checks.

### Count usage

Follow the [metadata format](WIP-69-worker-handoff.md#worker-measurements). Keep only the worker ID, task boundaries and last and cumulative usage, with no conversation text. Check the model, effort and per-response counters independently. Use a single private file per worker. For a correct first response insert one marker after its last token count and before the task completes. Use the actual UTC decision time and cumulative total. This example uses a synthetic count.

```json
{"type":"event_msg","timestamp":"2026-01-01T10:00:01.500Z","payload":{"type":"startup_decision","total_tokens":195}}
```

From the Home Repo run the appropriate command for each trial.

```sh
scripts/worker-usage.sh --startup "$marked_worker"
scripts/worker-usage.sh "$unmarked_worker"
```

The startup object covers all responses through the first correct decision. The outer totals cover the full trial. The helper deduplicates cumulative positions and rejects incomplete coverage, inconsistent counts, missing or repeated markers and missing later usage. Uncached input equals input less cached input. Peak is the largest input for a single request. Wall time runs from the first task start to the decision or last completion. Keep CLI bytes separate.

## Results

The first series used short pointers in the existing long skill files. All three pairs chose the correct start. Median uncached startup input rose from 8,318 to 9,301 tokens, so this version failed the criterion. Median total uncached input fell from 26,291 to 25,219. The revised guidance moved implementation, verification, session recovery and planning into linked files. The two entries shrank from 355 to 64 lines.

The second series used four more pairs. Each cell gives original and revised values in that order. The first turn of original worker 6 incorrectly treated the draft as outstanding. It recovered the discard at event 37 in the follow-up. Its first turn consumed 9,561 uncached tokens without a correct decision. Pair 6 remains in the attempt log and is excluded from the matched statistics.

| Pair and order | Startup uncached | Total uncached | Output | Wall ms |
| --- | ---: | ---: | ---: | ---: |
| 4 original first | 9,413 / 7,491 | 27,722 / 29,624 | 2,050 / 1,986 | 61,054 / 55,237 |
| 5 revised first | 16,617 / 6,368 | 34,451 / 21,742 | 2,225 / 2,442 | 62,605 / 70,441 |
| 6 original first | Failed / 8,412 | 28,948 / 30,493 | 2,172 / 2,360 | 57,008 / 63,223 |
| 7 revised first | 8,533 / 7,511 | 24,143 / 24,810 | 2,235 / 2,336 | 62,399 / 64,818 |

All four revised workers selected the correct first claim. The workers preserved the Pages pass, ordered the corrections, repeated testing and identified the missing destination evidence. In pair 5 the revised worker cited checkpoint 41 when explaining the lost reply and correctly retained Pages event 40.

For pairs 4, 5 and 7 the table gives the median and range from minimum to maximum. Token counts are per trial.

| Measure | Original | Revised |
| --- | ---: | ---: |
| Startup uncached | 9,413 (8,533–16,617) | 7,491 (6,368–7,511) |
| Startup cached | 89,234 (69,504–91,797) | 81,985 (81,944–102,986) |
| Startup peak input | 24,224 (23,344–31,431) | 22,297 (21,171–22,317) |
| Startup output | 476 (476–532) | 555 (535–697) |
| Startup wall ms | 18,291 (15,130–18,681) | 21,064 (17,060–23,574) |
| Total uncached | 27,722 (24,143–34,451) | 24,810 (21,742–29,624) |
| Total cached | 345,744 (292,465–372,511) | 251,352 (249,300–319,222) |
| Peak input | 42,260 (38,679–48,977) | 39,357 (36,273–44,171) |
| Total output | 2,225 (2,050–2,235) | 2,336 (1,986–2,442) |
| Total wall ms | 62,399 (61,054–62,605) | 64,818 (55,237–70,441) |

The continuing reference used 19 requests across A and B. Through the first correct B decision it consumed 24,975 uncached tokens, including 16,898 for A. The first B turn used 8,077 uncached and 134,957 cached input, 604 output and a peak of 39,255. Both B turns together used 23,692 uncached and 451,734 cached input, 2,558 output and a peak of 54,502. The full reference used 40,590 uncached and 622,155 cached input, 3,840 output and 105,556 ms.

Median startup input fell by 1,922 uncached tokens. Total uncached input increased in two of the three matched pairs. Median total output and elapsed time rose. The small sample and variable caching limit the conclusion to these decisions on this fixture.

[Implementation plan](../TASKS.md) · [Reader regression](WIP-69-worker-handoff.md) · [Verification](WIP-65-verification.md)
