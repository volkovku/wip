#!/usr/bin/env bash
# Run uncached Go tests and retain the original stream and diagnostics.
set -euo pipefail
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
umask 077
work=$(mktemp -d /var/tmp/wip-go.XXXXXX)
printf 'Logs: %s\n' "$work"
printf 'Command: go test -count=1 -json'
printf ' %q' "$@"
printf '\n'
go version
printf 'CPUs: %s\n' "$(nproc)"
status=0
/usr/bin/time -f 'wall=%es user=%Us system=%Ss peak_rss=%MKiB' -o "$work/resources" \
  go test -count=1 -json "$@" >"$work/events.json" 2>"$work/diagnostics" || status=$?
cat "$work/resources"
jq -rs '
  (map(select(.Action == "output" and (.Output | test("\\(cached\\)")) and (.Test == null)) | .Package)) as $cached |
  (map(select(.Action == "pass" or .Action == "fail" or .Action == "skip"))) as $results |
  ($results[] | .Package as $pkg |
    [if .Test then "test" else "package" end,
     ($pkg + if .Test then "/" + .Test else "" end),
     (if ($cached | index($pkg)) then "cached" else .Action end),
     (.Elapsed // "missing")] | @tsv),
  (if any($results[]; .Test and (.Action == "pass" or .Action == "fail")) then empty
   else "missing test results" end),
  (if any($results[]; .Test == null) then empty else "missing package results" end)
' "$work/events.json" | tee "$work/summary"
if rg -q '^(missing |package\s+\S+\s+cached\s)' "$work/summary"; then
  exit 1
fi
exit "$status"
