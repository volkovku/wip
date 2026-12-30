#!/usr/bin/env bash
set -euo pipefail
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
umask 077
script_dir=$(cd -- "$(dirname -- "$0")" && pwd -P)
source "$script_dir/results.sh"
work=$(mktemp -d /var/tmp/wip-verify.XXXXXX)
echo "Logs: $work"
export GOMAXPROCS=4
# Full coverage is independent of inherited flags and persisted Go defaults.
export GOFLAGS= GOENV=off
unset WIP_RELEASE WIP_VERIFY_EMBEDDED
export XDG_DATA_HOME="$work/data"
declare -A running
failed=0
declare -A coverage
checks=(go race vet build firefox offline docs embedded)
start() {
  local name=$1
  shift
  printf '%q ' "$@" > "$work/$name.command"
  date -u +%FT%TZ > "$work/$name.start"
  local prefix=()
  local resource="$work/$name.resources"
  if [[ $name == firefox ]]; then
    resource="$work/$name.wrapper.resources"
    prefix=(env WIP_BROWSER_RESOURCES="$work/$name.resources")
  fi
  if [[ $name == go || $name == race ]]; then
    # Time go test inside Bubblewrap so the supervisor cannot mask its CPU and RSS.
    prefix=(bwrap --die-with-parent --unshare-pid --dev-bind / / --proc /proc --)
  fi
  setsid bash -c '
    status=0
    report=$1
    shift
    "$@" || status=$?
    printf "%s\n" "$status" > "$report.exit"
    date -u +%FT%TZ > "$report.end"
    exit "$status"
  ' _ "$work/$name" "${prefix[@]}" /usr/bin/time -v -o "$resource" "$@" > "$work/$name.log" 2>&1 &
  running[$!]=$name
}

record() {
  local name=$1 status=$2 reason=${3:-}
  if [[ ! -f $work/$name.end ]]; then date -u +%FT%TZ > "$work/$name.end"; fi
  printf '%s\n' "$status" > "$work/$name.status"
  if ((status != 0)); then
    failed=1
    printf '%s exit %s, log %s\n' "$name" "$status" "$work/$name.log"
    if [[ -n $reason ]]; then
      printf '  %s\n' "$reason"
    elif [[ $name == go || $name == race ]]; then
      go_diagnostics "$work/$name.report" 2>>"$work/$name.parser"
    else
      plain_diagnostics "$work/$name.log" 2>>"$work/$name.parser"
    fi
  fi
}

summarize_go() {
  local name=$1 report=$work/$1.report
  go_results "$work/$name.log" "$report" &&
    jq -r '.rows[] | .[1] //= "package" | @tsv' "$report" > "$work/$name.summary" &&
    coverage[$name]=$(jq -er 'select(.verified) | "\(.counts.pass) passed, \(.counts.skip) skipped"' "$report")
}

embedded_passed() {
  local test
  for test in TestPlanTranslationOffline{,/ru,/en,Limits,Limits/input,Limits/output,Limits/many_sentences,LegacyCache}; do
    rg -q "^[[:space:]]*--- PASS: $test " "$work/embedded.log" || return 1
  done
}

validate() {
  local name=$1 status=$2 reason=
  if [[ $name == go || $name == race ]]; then
    if ! summarize_go "$name" 2>"$work/$name.parser"; then
      if ((status == 0)); then status=1; fi
      if [[ -s $work/$name.parser ]]; then reason='Go result parser failed'; fi
    fi
  fi
  if ((status == 0)); then
    case "$name" in
      firefox)
        if [[ ! -s $work/firefox.resources ]]; then reason='missing Firefox resources'
        elif ! rg -qx 'PASS isolated Firefox dashboard' "$work/$name.log"; then reason='missing isolated Firefox pass'
        fi ;;
      offline) rg -q '^--- PASS: TestOfflineRelease ' "$work/$name.log" || reason='missing TestOfflineRelease pass' ;;
      embedded) embedded_passed || reason='missing required embedded translation pass' ;;
    esac
  fi
  if [[ -n $reason ]] && ((status == 0)); then status=1; fi
  record "$name" "$status" "$reason"
  return "$status"
}

finish_one() {
  local pid name status=0
  wait -n -p pid "${!running[@]}" || status=$?
  name=${running[$pid]}
  unset "running[$pid]"
  validate "$name" "$status" || status=$?
  if [[ $name == build ]]; then
    if ((status == 0)); then
      start firefox bash scripts/test-dashboard.sh "$work/wip"
    else
      for name in firefox offline; do
        echo "Blocked by failed release build" > "$work/$name.log"
        record "$name" 125 "blocked by failed build"
      done
    fi
  elif [[ $name == firefox ]]; then
    start offline env WIP_RELEASE="$work/wip" CGO_ENABLED=0 go test -count=1 -v ./scripts
  fi
}

cancel() {
  local pid name status
  trap - INT TERM HUP
  for pid in "${!running[@]}"; do
    kill -TERM -- "-$pid" 2>/dev/null || true
  done
  for pid in "${!running[@]}"; do
    wait "$pid" 2>/dev/null || true
  done
  for name in "${checks[@]}"; do
    if [[ -f $work/$name.status ]]; then continue; fi
    if [[ -s $work/$name.exit ]]; then
      read -r status < "$work/$name.exit"
      validate "$name" "$status" || true
    else
      : >> "$work/$name.log"
      record "$name" "$1" cancelled
    fi
  done
  echo cancelled
  exit "$1"
}
trap 'cancel 130' INT
trap 'cancel 143' TERM
trap 'cancel 129' HUP

# The two suites and release build start together. Keep the third slot
# available for the dependent Firefox and offline checks as each finishes.
start go go test -count=1 -json -p=2 -parallel=4 ./...
start race go test -race -count=1 -json -p=2 -parallel=4 ./...
start build env CGO_ENABLED=0 go build -p=2 -o "$work/wip" ./cmd/wip
pending=(vet docs embedded)
while (("${#running[@]}" > 0)); do
  finish_one
  while (("${#running[@]}" < 3 && "${#pending[@]}" > 0)); do
    case "${pending[0]}" in
      vet) start vet go vet -p=2 ./... ;;
      docs) start docs bash scripts/check-docs.sh ;;
      embedded) start embedded env WIP_VERIFY_EMBEDDED=1 go test -count=1 -v ./internal/server/dashboard -run TestPlanTranslationOffline ;;
    esac
    pending=("${pending[@]:1}")
  done
done
if ((failed)); then
  echo 'FAIL verification'
else
  printf 'go: %s\nrace: %s\n' "${coverage[go]}" "${coverage[race]}"
  echo 'PASS all 8 checks, including Firefox, offline release and 8 embedded translation results'
fi
exit "$failed"
