#!/usr/bin/env bash
# Given a private absolute release path, check the normal CLI lifecycle.
set -euo pipefail
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
if (( $# != 1 )); then echo 'Usage: delivery-smoke.sh PRIVATE/wip' >&2; exit 2; fi
binary=$(realpath -e -- "$1")
home=$(mktemp -d /var/tmp/wip-smoke.XXXXXX)
trap 'rm -rf -- "$home"' EXIT
mkdir -m 700 "$home"/{data,config,cache,run}
# A different data directory alone still shares the user's service socket.
bwrap --unshare-pid --unshare-net --die-with-parent --ro-bind / / --bind "$home" "$home" \
  --dev /dev --proc /proc --chdir "$home" --setenv HOME "$home" \
  --setenv XDG_CONFIG_HOME "$home/config" --setenv XDG_DATA_HOME "$home/data" \
  --setenv XDG_RUNTIME_DIR "$home/run" --setenv XDG_CACHE_HOME "$home/cache" \
  -- bash -euo pipefail -c '
    binary=$1
    help=$("$binary" --help)
    [[ $help == *server-start* && $help == *project-list* ]]
    [[ $("$binary" server-state) == stopped ]]
    if error=$("$binary" project-list --json 2>&1); then exit 1; fi
    [[ $error == *"wip server-start"* && $("$binary" server-state) == stopped ]]
    echo "PASS help, stopped state and offline project-list without startup"
    endpoint=$("$binary" server-start)
    [[ $endpoint =~ ^http://127\.0\.0\.1:[0-9]+/rpc$ ]]
    [[ $("$binary" server-state) == "running $endpoint" ]]
    [[ $("$binary" project-list --json) == "[]" ]]
    "$binary" server-stop
    [[ $("$binary" server-state) == stopped ]]
    echo "PASS private loopback startup, empty project list and shutdown"
  ' smoke "$binary"
