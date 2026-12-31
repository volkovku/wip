#!/usr/bin/env bash
# Run from the destination wip Git root inside the reserved testing attempt.
# The worker records the real outcome after completing any additional checks.
set -euo pipefail
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
if (( $# != 6 )); then
  echo 'Usage: delivery.sh SKILLS_ROOT WIP_BIN REQUEST.json POLICY.json FULL_LOGS VERIFIED.json' >&2
  exit 2
fi
umask 077
work=$(mktemp -d /var/tmp/wip-destination.XXXXXX)
echo "Logs: $work"
trap 'echo "$?" >"$work/status"; date -u +%FT%T.%6NZ >"$work/end"' EXIT
date -u +%FT%T.%6NZ >"$work/start"
skills=$(realpath -e -- "$1")
cli=$2 request=$3 policy=$4 logs=$5 verified=$6
lock=${WIP_VERIFY_LOCK:-}
unset WIP_VERIFY_LOCK
jq -e --arg root "$PWD" --arg skills "$skills" '
  .checkouts[0].destination==$root and
  ((.checkouts|map(.name))==["wip"] or
    ((.checkouts|map(.name))==["wip","skills"] and .checkouts[1].destination==$skills))
' "$request" >/dev/null
src=$(jq -er '.checkouts[0].source' "$request")
src_extra=() dst_extra=()
if jq -e '.checkouts[1]' "$request" >/dev/null; then
  src_extra=("$(jq -er '.checkouts[1].source' "$request")")
  dst_extra=("$skills")
fi

inspect() {
  local where=$work/$1 root
  mkdir "$where"
  "$skills/scripts/delivery-source.sh" "$cli" "$request" >"$where/report"
  for root in "$src" "${src_extra[@]}" "$PWD" "${dst_extra[@]}"; do
    git -C "$root" diff --check
    git -C "$root" diff --cached --check
    git -C "$root" status --short --branch --untracked-files=all >>"$where/status"
  done
  (cd "$src" && bash scripts/delivery-inputs.sh "${src_extra[@]}") >"$where/source"
  bash scripts/delivery-inputs.sh "${dst_extra[@]}" >"$where/destination"
  bash scripts/delivery-policy.sh "$where/report" "$policy" "$logs" "$verified" \
    "$where/source" "$where/destination" "$cli" >"$where/decision"
}

run() {
  local name=$1
  shift
  date -u +%FT%T.%6NZ >"$work/$name.start"
  printf '%q ' "$@" >"$work/$name.command"
  "$@" >"$work/$name.log" 2>&1
  date -u +%FT%T.%6NZ >"$work/$name.end"
}

inspect before
decision=$(jq -er .decision "$work/before/decision")
jq -r '.decision+" — "+.reason' "$work/before/decision"
(
  export GOENV=off GOFLAGS= GOMAXPROCS=4
  case $decision in
    full)
      prefix=()
      if [[ -n $lock ]]; then prefix=(flock "$lock"); fi
      run full "${prefix[@]}" bash scripts/verify.sh ;;
    reduced) ;;
    *) exit 1 ;;
  esac
  run build env CGO_ENABLED=0 go build -o "$work/wip" ./cmd/wip
  run smoke bash scripts/delivery-smoke.sh "$work/wip"
  run focused go test -count=1 -v ./cmd/wip -run 'Delivery|VerifiedCheckpoint|ReviewTaskReturnedSource|TestOfflineCommands'
  for name in TestDelivery TestOfflineCommands; do
    grep -q "^--- PASS: $name " "$work/focused.log"
  done
  run approval bash scripts/test-dashboard.sh "$work/wip" --quick --case approval
  grep -qx 'Question history retained and explicit approval released revision 3' "$work/approval.log"
  grep -qx 'PASS isolated Firefox dashboard' "$work/approval.log"
  run docs bash scripts/check-docs.sh
  if (( ${#dst_extra[@]} )); then run companion bash -c 'cd "$1" && bash tests/scripts/run.sh' _ "$skills"; fi
)
inspect after
diff -qr -- "$work/before" "$work/after"
echo 'PASS destination checks'
