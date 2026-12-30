# WIP-74 — Review timing and offline translation under load

The original and diagnostic runs exercised the live RPC status call and the offline translation limits. The diagnostics identify which operation failed and when. A timeout before the first response byte can include client setup, server work and transport delay. The measurements cannot assign that delay to one component.

## Reproduce the comparison

Use the [WIP-65 verification procedure](WIP-65-verification.md) with the prepared offline runtime and Firefox dependencies. Run from the repository root with one suite at a time. The original source was `1fa1b3e0422217137dc60d4876f8eccc1c681a5d`. The diagnostic source adds the fixture changes below. We used Go 1.27.5-X:nodwarf5 on Linux amd64, Puppeteer 26.3.0 and the same runtime archive in both sets. We retained the build cache and disabled test result caching. The first run may include compilation that later runs reuse.

```sh
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp GOMAXPROCS=4 GOFLAGS= GOENV=off
export WIP_BROWSER_PREFIX="${WIP_BROWSER_PREFIX:?Set the prepared Puppeteer prefix}"
unset WIP_RELEASE WIP_VERIFY_EMBEDDED
umask 077
taskset -pc "$$"
cat /proc/loadavg
go test -count=1 -race ./internal/rpc -run '^TestReviewTimingStatusLimit$'
WIP_VERIFY_EMBEDDED=1 go test -count=1 ./internal/server/dashboard -run '^TestPlanTranslationOfflineLimits$'
```

Repeat the two focused commands once, then use the runner's package settings. Choose a restricted mask from the available CPUs. The default here was 0–17.

```sh
go test -race -count=1 -json -p=2 -parallel=4 ./internal/rpc
WIP_VERIFY_EMBEDDED=1 go test -count=1 -v ./internal/server/dashboard -run TestPlanTranslationOffline
bash scripts/verify.sh
taskset -c 0-7 bash scripts/verify.sh
```

Record UTC start and end, affinity and the first value of `/proc/loadavg` before and after each command. Use GNU time with `-v` for resources. Keep each command's unfiltered log, exit status and resource report in a private directory. For full runs inspect each job's `.start`, `.end`, `.status`, `.resources` and `.log` in the printed directory. Match the RPC race result in `race.summary` and all three limit cases in `embedded.log`. The ordinary and race dashboard packages skip the offline limit test and contribute no offline passes.

## Measurements

All starts are UTC on 2026-12-30. Load is the host's one-minute average, which includes other processes. Focused times are Go package elapsed seconds. Package runs report the named test and total package elapsed seconds. All focused and package runs used CPUs 0–17.

| Source | Case | Start | Load | Seconds | Exit |
| --- | --- | --- | --- | ---: | ---: |
| Original | RPC race focus 1 | 19:03:48 | 1.52 → 1.63 | 19.289 | 0 |
| Original | Offline focus 1 | 19:04:21 | 1.58 → 5.06 | 43.350 | 0 |
| Original | RPC race focus 2 | 19:05:13 | 4.82 → 4.56 | 19.442 | 0 |
| Original | Offline focus 2 | 19:05:36 | 4.56 → 4.70 | 47.156 | 0 |
| Original | RPC race package | 19:06:27 | 4.32 → 3.98 | 18.64 / 174.072 | 0 |
| Original | Offline package | 19:09:25 | 3.98 → 3.60 | 41.95 / 61.363 | 0 |
| Diagnostics | RPC race focus 1 | 19:36:35 | 4.14 → 3.48 | 19.283 | 0 |
| Diagnostics | Offline focus 1 | 19:36:58 | 3.28 → 2.75 | 42.807 | 0 |
| Diagnostics | RPC race focus 2 | 19:37:45 | 2.75 → 2.70 | 19.365 | 0 |
| Diagnostics | Offline focus 2 | 19:38:08 | 2.48 → 2.61 | 42.151 | 0 |
| Diagnostics | RPC race package | 19:38:55 | 2.61 → 3.04 | 18.11 / 182.416 | 0 |
| Diagnostics | Offline package | 19:42:01 | 3.04 → 4.52 | 46.33 / 66.136 | 0 |

Full runs used the unmodified runner. The offline column shows the entire limit test and its `many_sentences` case in seconds. Wall time covers the whole runner. The status column is the runner exit.

| Source and CPUs | Start | Load | Wall (s) | RPC race (s) | Offline / many sentences (s) | Exit |
| --- | --- | --- | ---: | --- | --- | ---: |
| Original 0–17 | 19:10:32 | 3.47 → 5.71 | 330.12 | pass 24.85 | pass 72.00 / pass 24.49 | 0 |
| Original 0–7 | 19:16:05 | 5.71 → 5.42 | 321.41 | pass 25.42 | pass 72.21 / pass 28.93 | 0 |
| Diagnostics 0–17 | 19:43:12 | 4.52 → 5.62 | 311.57 | fail 19.98 | pass 66.10 / pass 22.72 | 1 |
| Diagnostics 0–7 | 19:48:26 | 5.62 → 5.09 | 315.40 | fail 13.6 | pass 70.41 / pass 26.93 | 1 |

| Source and CPUs | Race job UTC | RPC race target UTC | Embedded job UTC |
| --- | --- | --- | --- |
| Original 0–17 | 19:10:32–19:16:02 | 19:12:20–19:12:45 | 19:13:34–19:15:21 |
| Original 0–7 | 19:16:05–19:21:26 | 19:17:59–19:18:24 | 19:19:09–19:20:50 |
| Diagnostics 0–17 | 19:43:12–19:48:23 | 19:44:51–19:45:11 | 19:45:58–19:47:39 |
| Diagnostics 0–7 | 19:48:26–19:53:42 | 19:50:13–19:50:26 | 19:51:20–19:53:05 |

The original suites passed all eight jobs. Both diagnostic suites failed only in the race job. The 0–17 test stopped after the named step while waiting for the first response byte (2.001146986 s). The 0–7 test stopped before the step in the same phase (2.001045649 s). The 0–7 race job also failed in the separate `TestQuerySnapshot` case with `Could not record query`. All four ordinary RPC counterparts passed. Every embedded job ran inside the race job, but each started after the RPC target finished. The two failures cannot be attributed to concurrent embedded translation in these runs.

## Diagnostics and limits

The RPC test still exercises the live handler at the 8 MiB boundary. It checks the legacy response and the client's branch and work fields before and after the named step. A test-local HTTP trace distinguishes waiting for the first response byte from processing a response. The failure includes the step position, elapsed time and a fixed class such as deadline or protocol. The elapsed time covers the client call, including validation. The two-second deadline in `internal/rpc/call.go` still covers the HTTP exchange. A controlled expired context and a malformed response exercise the two phases without printing the URL, branch or response body.

The offline fixture still checks 502 for input and output limits, including a repeat without a runtime, and 200 with the last translated sentence for `many_sentences`. An in-process observer on the request context supplies only a fixed failure class. It distinguishes a request deadline from a deadline returned by translation while the request is live, a worker exit, filesystem errors and other failures. The POST helper measures elapsed time and reports the expected and actual status. A synthetic provider deadline checks the diagnostic and the unchanged generic 502 body. The browser receives the same response, and the request and shared translation job retain their separate 45-second deadlines. A worker exit alone does not establish a decoder cutoff.

```sh
go test -count=1 -run '^(TestReviewTimingStatusDiagnostics|TestPlanTranslationDiagnostics)$' ./internal/rpc ./internal/server/dashboard
go test -count=1 -race ./internal/rpc -run '^(TestReviewTimingStatusLimit|TestReviewTimingStatusDiagnostics|TestStatusActivityLimit|TestSessionStatus.*)$'
```

At 19:23:27 the controlled checks failed because the RPC error included the URL and the translation class was empty. A launcher error at 19:24:03 exited 127 before starting Go. The corrected invocation at 19:24:09 passed both checks.

### Concurrent observations outside the paired comparison

Two additional race regression attempts overlapped another full suite on CPUs 0–17. Both failed before the named step, awaiting the first response byte. The command starting at 19:24:23 hit the deadline after 2.000988245 s (load 6.27 → 7.83). The command starting at 19:26:51 failed after 2.001019485 s (8.73 → 9.56). The same command passed on a new attempt starting at 19:29:05 after the other suite ended (5.08 → 3.76). A separate profiling run at 19:28:38 also passed. An embedded regression run starting at 19:25:14 passed with `many_sentences` taking 36.18 s (7.60 → 8.80).

The RPC failures occurred under competing work in both diagnostic full runs and the two extra race attempts. The observations cannot establish which component exhausted the deadline or whether a CPU mask prevents recurrence. The offline test expects both the input and output rejections. Its total spans multiple requests, each with a separate 45-second budget. Future investigations should correlate first-byte delays with the server status read, response preparation and write under the same load.

### Separate handler timing probe

After the four suites, a private Go test overlay timed the live fixture on CPUs 0–17 with `go test -count=1 -race -v -overlay=probe.json ./internal/rpc -run '^TestReviewTimingStatusLimit$'`. The only difference between the two probe variants was the original direct status call or the diagnostic helper with HTTP tracing. Both retained the 8 MiB input, assertions and client deadline. The probe wrapped the status reader and response writer to record the store call duration, handler entry to first write and handler entry to return. The client duration includes validation after the HTTP exchange. These are separate samples, with the original operation first and last.

| Client | Start | Load | Before step first write (s) | After step read (ms) | After step first write (s) | After step handler (s) | After step client (s) |
| --- | --- | --- | ---: | ---: | ---: | ---: | ---: |
| Original | 19:53:44 | 4.69 → 4.06 | 1.338 | 44.19 | 1.326 | 1.356 | 4.066 |
| Diagnostics | 19:54:09 | 3.73 → 3.30 | 1.340 | 56.96 | 1.374 | 1.408 | 4.136 |
| Diagnostics | 19:55:01 | 2.35 → 2.33 | 1.333 | 51.64 | 1.336 | 1.360 | 4.131 |
| Original | 19:55:24 | 2.14 → 2.26 | 1.358 | 52.88 | 1.329 | 1.360 | 4.092 |

All four probes passed. First write consumed about two thirds of the two-second exchange budget after the step. The store read took under 64 ms in every probe. Most handler time fell between the status read and first write, which includes result encoding, size checks and scheduling. The probes did not isolate those costs or measure them during a timeout. The small spread and varying load prevent attributing the difference to tracing. The next comparison should collect the same server intervals during a failing full-suite attempt and separate encoding from size checks before changing either path.

[Implementation plan](../TASKS.md) · [Verification procedure](WIP-65-verification.md)
