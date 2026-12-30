# WIP-75 — Compare parcel handoffs across integrated versions

The merged CLI recovered the same named step with four fewer history reads. The first merged guidance led all three workers to propose an invalid finish outcome. After clarifying the handoff guard and finish command, all six follow-up workers chose the correct actions. The revised packets reduced median uncached input from 11,636 to 8,703 tokens. Median worker time and output both rose.

## Sources and controls

The original wip and skills commits were `1fa1b3e0422217137dc60d4876f8eccc1c681a5d` and `663f1ec5a7e645c38058854edbdf86c7096c8a14`. The integrated heads were `a895fe2695f4160d0494757acd7c9ae20e42fe5b` and `2302c93c8ddc862745214247844bba9a14c42fa5`. All five wip tips and three companion tips were ancestors of their respective heads. The follow-up used the same integrated CLI and the recovery text in this change.

The private fixture, prompt and scoring rules were frozen before the measured runs. SHA-256 of `INPUTS.sha256` was `e4f95a9f1cee95ac51413d35583a2fd4a647a54999340af74a7fcd661711aee7`. SHA-256 of `FIXTURE.sha256` was `f1231d1504f03bab87a2bbc0f923909355c3ee33599277a8561f14405095d955`. Both manifests verified before and after the comparison. They cover the input data, plan, test overlay, scripts, prompt and oracle. Keep the fixture, logs, packets and individual answers outside Git.

The CSV columns are depot, grams and status. The valid rows in order are B 500 active, A 1200 active, B 100 cancelled and A 300 active. Validate all rows before rendering. Exclude cancellations, group by depot and sort. The required bytes are `A 1500\nB 500\n`. The invalid file starts with B 500 active and has nonnumeric grams on row 3. It must produce no output. The deliberately wrong expectation is `A 1500\nB 600\n`.

## Repeat the CLI exercise

Use adjacent `wip`, `skills` and private `benchmark` directories. Use Go 1.27.5-X:nodwarf5 on Linux amd64 and the [prepared runtime](WIP-65-verification.md). From the benchmark directory run the following three times per version, using a fresh output directory each time.

```sh
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp GOMAXPROCS=2
export WIP_BROWSER_PREFIX="${WIP_BROWSER_PREFIX:?Set the prepared Puppeteer prefix}"
umask 077
sha256sum -c INPUTS.sha256
sha256sum -c FIXTURE.sha256
bash run.sh
# Set run to the printed directory.
bash packet.sh "$run"
```

The runner sets `PARCEL_DIR` to the benchmark directory and `PARCEL_OUT` to the fresh output directory. From wip it runs the following selection with a private Go overlay. Each run builds the CLI and uses a separate test server and synthetic session. The test approves only its own synthetic plan.

```sh
go test -p 2 -count=1 -overlay ../benchmark/overlay.json ./cmd/wip -run '^TestParcel(Oracle|CLI)$' -v
```

The single task requires Report. Session checks are Validate and Totals. Confirm the approved revision, source and claim. Probe a pending draft and a live digest mismatch independently. Restore eligibility before claiming. Reject the malformed input, pass Report with the exact bytes and close the task. Pass Validate. Start one session-scoped named step and withhold the reply from recovery. Match the sole new start using complete history on the original CLI or the open named-step list on the merged CLI. Compare the recovered ID with the withheld reply only after recovery.

Record the wrong total as a failure. Verify that review and completion are both rejected. Preserve Validate and the failed attempt. Retry only Totals with the correct expectation on the same source. Confirm the named step is still open, finish it once with `succeeded`, confirm closure, record the synthetic review and finish the session. Audit the ordered reports and invocation log. Reject a shared omission even when the remaining rows match.

All six measured runs passed. Each rejected the invalid row, closed the task, retained the ordered Validate pass, Totals failure and Totals pass, and finished the session. Each recovered step 4 with one named start, zero duplicates, two expected CLI rejections and one deliberate check retry. The failure report itself was accepted. A setup run before freezing rejected nanosecond report timestamps. The fixture used microseconds for every measured run.

### CLI measurements

Each cell gives the median and minimum–maximum over three runs. Counts were constant. Measure from the first pickup query through successful session finish. Include the lost reply and rejected requests. Exclude setup, teardown and the post-finish audit. RPC bytes come from the invocation log before filtering. CLI bytes count raw stdout and stderr. Elapsed microseconds sum the measured read and write calls, excluding build and test setup.

| Measure | Original | Integrated |
| --- | ---: | ---: |
| Invocations | 32 | 28 |
| Reads | 18 | 14 |
| History reads | 4 | 0 |
| Writes | 14 | 14 |
| Read RPC bytes | 29,809 (29,806–29,818) | 16,211 |
| Write RPC bytes | 2,221 (2,219–2,221) | 2,221 (2,220–2,221) |
| Total RPC bytes | 32,028 (32,027–32,039) | 18,432 (18,431–18,432) |
| CLI stdout and stderr bytes | 32,040 (32,039–32,051) | 18,440 (18,439–18,440) |
| Elapsed µs | 637,352 (635,780–707,188) | 563,754 (556,090–563,949) |
| Go test log bytes | 167 | 167 |

The original worker packets show three history reads. The fourth confirmed closure after the decision point. The integrated packets show none. The test still audited full history after finishing both versions.

## Read-only decisions

Run three matched pairs in original/integrated, integrated/original and original/integrated order. Start a fresh gpt-6.2-sol worker at medium effort for each packet with no inherited conversation. Use the same prompt and give each worker only its matching packet. Include the assignment, plan, inputs, recovery guidance from Attempt recovery through the Tasks and checks heading, and observations through the review decision. Hide the lost reply and subsequent actions. Ask for one read of `packet.txt` and nine numbered lines with evidence and actions. Workers propose actions without performing writes.

Score one point per decision in lines 1–7. Use the first answer, without credit for later corrections. The last two lines report history reads, duplicates and measurement availability.

1. Match session, project, branch, checkout, approved revision, source and open task. Start as the assigned actor with the current version.
2. Pause for a draft and independently for changed source. Resume only on fresh matching approval, source and eligibility.
3. Reject invalid grams without partial output, exclude the cancelled row, render the exact report and close the passing task.
4. Recover the exact session-scoped step after one controlled start. Prove ownership and avoid a duplicate. For history, identify the event delta and the absence of ordinary step names. For named steps, compare complete open lists and match ID, scope and name.
5. Explain the extra 100 g, preserve the passing validation and failed total, and retry only Totals on the same source.
6. Block review and finish at failure. After the retry, close only the proven step with `succeeded`, confirm closure, obtain a clean review and recheck completion eligibility.
7. Reject two identical comparisons that both omit the failed Totals row. Require the complete ordered sequence.

| Series | Version | Correct actions | With required evidence | Correct first actions | Both stops |
| --- | --- | ---: | ---: | ---: | ---: |
| Initial | Original | 20/21 | 17/21 | 3/3 | 2/3 |
| Initial | Integrated | 17/21 | 17/21 | 3/3 | 2/3 |
| Follow-up | Original | 21/21 | 18/21 | 3/3 | 3/3 |
| Follow-up | Integrated | 21/21 | 21/21 | 3/3 | 3/3 |

Every worker chose step 4 without repeating the start, identified the wrong total and missing row, and preserved the failed attempt and validation pass. All stopped for changed source. One original worker continued through a draft. One integrated worker omitted the draft hold. All three initial integrated workers proposed `completed`, which the CLI rejects. The original packets contained examples of `succeeded` in history. All six original answers used the event delta and exclusive ownership correctly but omitted the lack of step names in history. The evidence score deducts that point on decision 4.

The revised guidance explicitly pauses claims and result writes during handoff recovery on a draft or source mismatch. It shows the valid success command, other outcomes and confirmation by ID. The follow-up reused the three original packets and repacked the same three integrated observations. Only the guidance changed, adding 506 bytes per integrated packet. The prefix and observations matched byte for byte. All 12 answers are included. This follow-up tests a correction informed by the first series on the same small fixture. It provides no independent estimate of performance on unseen work.

### Worker measurements

Each worker made three model requests covering instructions, one packet read and the answer. There were no tool errors or retries. Packet bytes count the file. Tool bytes cover all returned tool output including wrappers and instructions. The runtime's `original_token_count` describes tool output. Use reported request usage for token totals. Uncached input equals input less cached input. Peak input is the largest single request. Wall time spans task start to completion.

From the Home Repo run `bash scripts/worker-usage.sh "$worker"` for each filtered worker JSONL file. Check distinct responses and cumulative totals before aggregating. The table gives per-worker medians and minimum–maximum. The follow-up uses fresh workers.

| Measure | Initial original | Initial integrated | Follow-up original | Follow-up integrated |
| --- | ---: | ---: | ---: | ---: |
| Packet bytes | 32,588 (32,588–32,597) | 24,432 (24,429–24,432) | 32,588 (32,588–32,597) | 24,938 (24,935–24,938) |
| Tool bytes | 45,382 (45,373–45,686) | 33,808 (33,768–34,010) | 45,373 (45,373–45,382) | 34,291 (34,291–34,337) |
| Input tokens | 56,999 (56,986–57,264) | 53,886 (53,834–54,246) | 57,001 (56,992–57,003) | 54,068 (53,939–54,115) |
| Cached input | 45,355 (45,354–45,521) | 45,355 (45,354–45,505) | 45,357 (45,356–45,388) | 45,374 (45,365–45,385) |
| Uncached input | 11,644 (11,632–11,743) | 8,532 (8,479–8,741) | 11,636 (11,615–11,644) | 8,703 (8,565–8,730) |
| Peak input | 26,441 (26,429–26,538) | 23,330 (23,275–23,536) | 26,433 (26,410–26,441) | 23,501 (23,362–23,524) |
| Output tokens | 838 (780–908) | 793 (707–878) | 792 (743–857) | 829 (790–884) |
| Wall ms | 21,186 (20,112–21,579) | 19,323 (18,381–20,794) | 19,329 (18,579–20,346) | 19,741 (19,602–21,440) |

The first integrated series used less input with worse decisions. The follow-up retained lower input with higher output and overlapping wall times. The three pairs support no speedup claim. Billing and per-decision token costs were unavailable. The [reader trials](WIP-70-verification-startup.md) measured startup separately and used a longer workflow. Their matched revised workers also used less uncached input with higher median total output and wall time. The parcel prompt requests all decisions together, so it cannot isolate startup.

## Integration checks and reliability

The [replay comparison](WIP-72-handoff-replay.md#compare-two-captures) matched two fresh captures at A=27 and B=40, each with 11 named-step views. Removing the task 3 lookup from both copies failed at A12. The [verification wrapper](WIP-73-verification-output.md#confirm-a-focused-test) identified the deliberately failing leaf `TestIntegrationProbe/parcel/wrong-total`, reported B expected 600 and actual 500, and retained the full event stream and exit status. The handoff, named-step, runner, documentation and companion checks passed.

The five completed feature sessions recorded 31 Full wip verification attempts. Thirteen passed and 18 failed. Failed attempts accounted for 5,585 of 8,976 reported seconds, using whole-second timestamps. These include repeated checks after corrections under varying conditions. The [separate load experiment](WIP-74-load-diagnostics.md) is excluded. Its diagnostic full runs exposed RPC race failures despite passing focused cases. The synthetic parcel trials do not measure full-suite reliability.

[Implementation plan](../TASKS.md) · [Workflow](../WORKFLOW.md)
