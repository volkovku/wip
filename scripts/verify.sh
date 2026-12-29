#!/usr/bin/env bash
set -euo pipefail
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
umask 077
work=$(mktemp -d /var/tmp/wip-verify.XXXXXX)
echo "Logs: $work"
export GOMAXPROCS=4
# Full coverage is independent of inherited flags and persisted Go defaults.
export GOFLAGS= GOENV=off
unset WIP_RELEASE WIP_VERIFY_EMBEDDED
export XDG_DATA_HOME="$work/data"
declare -A running
failed=0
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
    date -u +%FT%TZ > "$report.end"
    exit "$status"
  ' _ "$work/$name" "${prefix[@]}" /usr/bin/time -v -o "$resource" "$@" > "$work/$name.log" 2>&1 &
  running[$!]=$name
}

record() {
  local name=$1 status=$2
  if [[ ! -f $work/$name.end ]]; then date -u +%FT%TZ > "$work/$name.end"; fi
  printf '%s\n' "$status" > "$work/$name.status"
  printf '%s exit %s\n' "$name" "$status"
  if ((status != 0)); then failed=1; fi
}

embedded_passed() {
  local test
  for test in TestPlanTranslationOffline{,/ru,/en,Limits,Limits/input,Limits/output,Limits/many_sentences,LegacyCache}; do
    rg -q "^[[:space:]]*--- PASS: $test " "$work/embedded.log" || return 1
  done
}

finish_one() {
  local pid name status=0
  wait -n -p pid "${!running[@]}" || status=$?
  name=${running[$pid]}
  unset "running[$pid]"
  if [[ $name == go || $name == race ]]; then
    jq -r 'select(.Action == "pass" or .Action == "fail" or .Action == "skip") | [.Package, .Test // "package", .Action, .Elapsed // "missing"] | @tsv' "$work/$name.log" > "$work/$name.summary" || status=1
  fi
  if ((status == 0)); then
    case "$name" in
      firefox) [[ -s $work/firefox.resources ]] && rg -qx 'PASS isolated Firefox dashboard' "$work/$name.log" || status=1 ;;
      offline) rg -q '^--- PASS: TestOfflineRelease ' "$work/$name.log" || status=1 ;;
      embedded) embedded_passed || status=1 ;;
      go|race) rg -q '"Action":"pass".*"Test":' "$work/$name.log" || status=1 ;;
    esac
  fi
  record "$name" "$status"
  if [[ $name == build ]]; then
    if ((status == 0)); then
      start firefox bash scripts/test-dashboard.sh "$work/wip"
    else
      for name in firefox offline; do
        echo "Blocked by failed release build" > "$work/$name.log"
        record "$name" 125
      done
    fi
  elif [[ $name == firefox ]]; then
    start offline env WIP_RELEASE="$work/wip" CGO_ENABLED=0 go test -count=1 -v ./scripts
  fi
}

cancel() {
  local pid name
  trap - INT TERM HUP
  for pid in "${!running[@]}"; do
    kill -TERM -- "-$pid" 2>/dev/null || true
  done
  for pid in "${!running[@]}"; do
    wait "$pid" 2>/dev/null || true
  done
  for name in "${checks[@]}"; do
    if [[ ! -f $work/$name.status ]]; then
      echo cancelled >> "$work/$name.log"
      record "$name" "$1"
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
exit "$failed"
