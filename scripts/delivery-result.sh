#!/usr/bin/env bash
# Print one non-sensitive source evidence reference to record on session-verify.
set -euo pipefail
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
if (( $# != 2 )); then echo 'Usage: delivery-result.sh FULL_LOGS VERIFIED.json' >&2; exit 2; fi
# Include the exact command and status files of the eight source checks.
# Bind the saved input capture by content so it can travel with the handoff.
inputs=$(sha256sum < "$2")
sum=$({
  printf '%s\n' "$inputs"
  cd -- "$1" && sha256sum {go,race,vet,build,docs,firefox,offline,embedded}.{command,status}
} | sha256sum)
echo "delivery-result:${sum%% *}"
