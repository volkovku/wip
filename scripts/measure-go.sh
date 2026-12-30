#!/usr/bin/env bash
# Run uncached Go tests and retain the original stream and diagnostics.
set -euo pipefail
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
umask 077
script_dir=$(cd -- "$(dirname -- "$0")" && pwd -P)
source "$script_dir/results.sh"

expected=()
while [[ ${1:-} == --expect ]]; do
  if [[ ! ${2:-} =~ ^[^[:space:][:cntrl:]:]+:[^[:space:][:cntrl:]:]+$ ]]; then
    echo 'Usage: measure-go.sh [--expect PACKAGE:TEST]... [Go test arguments]' >&2
    exit 2
  fi
  expected+=("$2")
  shift 2
done

work=$(mktemp -d /var/tmp/wip-go.XXXXXX)
printf 'Logs: %s\n' "$work"
printf 'go test -count=1 -json' > "$work/command"
printf ' %q' "$@" >> "$work/command"
printf '\n' >> "$work/command"
status=0
/usr/bin/time -f 'wall=%es user=%Us system=%Ss peak_rss=%MKiB' -o "$work/resources" \
  go test -count=1 -json "$@" >"$work/events.json" 2>"$work/diagnostics" || status=$?
printf '%s\n' "$status" > "$work/status"

summarize() {
  go_results "$work/events.json" "$work/report" "${expected[@]}" &&
    jq -r '
      .packages as $packages | .rows[] |
      [if .[1] == null then "package" else "test" end,
       (.[0] + if .[1] == null then "" else "/" + .[1] end),
       (if $packages[.[0]].cached then "cached" else .[2] end), .[3]] | @tsv
    ' "$work/report" > "$work/summary" &&
    jq -er 'select(.verified) | "\(.counts.pass) passed, \(.counts.skip) skipped"' "$work/report"
}

if ! counts=$(summarize 2>"$work/parser"); then
  if ((status == 0)); then status=1; fi
fi
if ((status != 0)); then
  printf 'FAIL go exit %s, logs %s and %s\n' "$status" "$work/events.json" "$work/diagnostics"
  if [[ -s $work/parser ]]; then
    echo '  Go result parser failed'
  else
    go_diagnostics "$work/report" "$work/diagnostics" 2>>"$work/parser"
  fi
  exit "$status"
fi

go version > "$work/version" 2>>"$work/parser"
printf 'CPUs: %s\n' "$(nproc)" > "$work/cpus"
cat "$work/version" "$work/cpus" "$work/resources"
printf 'PASS observed tests, %s, %s expected\n' "$counts" "${#expected[@]}"
