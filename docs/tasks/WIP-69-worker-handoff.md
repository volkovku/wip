# WIP-69 — Resume verification from a verified checkpoint

Exercise the [worker handoff](../WORKFLOW.md#worker-handoff) with an isolated server and CLI. Keep worker assignment, file comparison and usage measurement outside the application.

## Acceptance criteria

- Compare continuing work with fresh pickup after five dependent slices, interrupted testing, the first correction and transfer. Match approved contracts, verified source pairs, ownership, results, review gates, next actions and the final destination diff.
- Suspend pickup for a draft or changed source. Reject competing claims. Recover a recorded pass, preserve a failed check and retry only the outstanding work. Follow findings in repair order and repeat verification before the next review.
- Recover omitted details with one targeted query. Document the older-client path and stop on missing selectors. Check the companion checkout independently with the Home Repo source comparison fixtures.
- Compare equivalent worker trials on the same recorded observations. Report peak input per request, total uncached and cached input, output, worker starts and wall time separately from the deterministic CLI test.

## Verification

Run the isolated regression and related CLI tests.

```sh
go test -count=1 -v ./cmd/wip -run 'Test(SessionContext|TaskHandoffCLI|ReviewTiming|Delivery|WorkflowRecovery|WorkerHandoff)'
bash scripts/check-docs.sh
```

The test writes a temporary reader file with five pages. Each slice records a focused result and a verified checkpoint. The third task exceeds the 16 KiB view limit. The worker recovers its details with `task-show 3`. The two paths use the same commands and compare event histories after removing timestamps and normalizing temporary paths. Fresh pickup restarts the isolated server and reads the saved state. The fixture checks the resulting file at the destination against the verified snapshot and the expected diff.

The Home Repo runs `bash tests/scripts/run.sh` to check real Git repositories. After a successful comparison, editing only the companion file makes the previous source set fail verification.

## Replay

For a private measurement run, create a new directory and record the continuing path's CLI observations once.

```sh
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
replay=$(mktemp -d /var/tmp/worker-replay.XXXXXX)
WIP_HANDOFF_REPLAY_DIR="$replay" go test -count=1 -v ./cmd/wip -run '^TestWorkerHandoff$'
```

The test creates `A.jsonl` for the five slices and `B.jsonl` for the handoff through delivery. Each row has the query, its JSON reply and the live file digest. Each trial reads the same rows in order. Use bounded projections for the large contract and history. Keep private observations outside the checkout. The normal regression needs no replay directory or worker.

## Worker measurements

Run one read-only decision replay per strategy with the same model, effort, phase prompts, queries and requested outputs. Use a new worker without inherited chat for phase A in both trials. For phase B, send a follow-up to the same worker in the continuing trial and start a fresh worker in the split trial. Ask for the same decisions and selectors, using bounded `jq` reads of the stored replies. The workers replay the decisions once. The isolated Go test separately performs and verifies the actual writes and file changes.

The two trials used gpt-6.2-sol at medium effort and the same 27 phase A rows and 40 phase B rows. Both identified revision 1, the five slice claims, the targeted lookup for task 3, the draft and drift stops, interrupted step 11 and resume step 13. Both retained Pages, retried Layout, selected decision 56 and tasks 8 and 9 in finding order 2 then 1, repeated testing, selected review 10 and clean decision 75, then delivery tasks 11 and 12 and finish event 82. The fresh summary called correction-check events 62 and 66 markers and omitted the number of named testing step 20. It gave the correct correction task IDs. Verify the typed selectors in live replies before writing.

| Trial | Starts | Requests | Peak input per request | Total input | Cached input | Uncached input | Output | Wall time |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Continuing | 1 | 15 | 32,367 | 376,109 | 358,083 | 18,026 | 1,628 | 59.237 s |
| Fresh for B | 2 | 15 | 27,007 | 301,393 | 280,170 | 21,223 | 1,645 | 57.845 s |

Count only dedicated trial workers. Keep one private metadata file per worker with its session ID, UTC task start and completion timestamps, and each token count's last and cumulative usage. The Home Repo fixture `tests/scripts/run.sh` shows the JSONL schema in `first.jsonl`. Exclude conversation content. Compare model and effort against the trial assignment. From the Home Repo run the helper once per strategy.

```sh
scripts/worker-usage.sh "$continuing"
scripts/worker-usage.sh "$split_initial" "$split_final"
```

The helper counts distinct cumulative positions per worker, checks the increments and requires at least one new position per completed task. It rejects missing or inconsistent data. Input includes cached tokens. Wall time spans the first task start to the last completion, including the handoff. The trials overlapped. Fresh pickup reduced peak input by 5,360 tokens and increased uncached input by 3,197 tokens in this pair. It required another worker start and another initial context. Cache reuse and elapsed time can vary. These single runs establish neither general savings nor a timing advantage. CLI response bytes measure a different quantity.

[Implementation plan](../TASKS.md) · [Bounded handoff](WIP-68-session-context-views.md) · [Verification](WIP-65-verification.md)
