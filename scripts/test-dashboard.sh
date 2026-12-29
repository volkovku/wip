#!/usr/bin/env bash
# The local service shares a socket across data directories. Always launch it
# in a private network namespace, including focused runs.
set -euo pipefail
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
umask 077

usage() {
  echo 'Usage: test-dashboard.sh [binary] [--full | --quick [--case approval|timers]] [--evidence]' >&2
  exit 2
}

mode=
selected=
binary=
evidence_root=${WIP_BROWSER_EVIDENCE:-}
capture=0
while (($#)); do
  case "$1" in
    --quick|--full)
      [[ -z $mode ]] || usage
      mode=${1#--}
      ;;
    --case)
      [[ -z $selected && $# -ge 2 ]] || usage
      shift
      [[ $1 == approval || $1 == timers ]] || usage
      selected=$1
      ;;
    --evidence) capture=1 ;;
    -*) usage ;;
    *)
      [[ -z $binary && -n $1 ]] || usage
      binary=$1
      ;;
  esac
  shift
done
mode=${mode:-full}
[[ $mode == quick || -z $selected ]] || usage
if [[ -n $evidence_root ]]; then
  capture=1
fi

script_dir=$(cd -- "$(dirname -- "$0")" && pwd -P)
binary=$(realpath -e -- "${binary:-./wip}")
prefix=$(realpath -e -- "${WIP_BROWSER_PREFIX:?Set WIP_BROWSER_PREFIX to the Puppeteer installation prefix}")
firefox=$(realpath -e -- "${WIP_FIREFOX:-$(command -v firefox)}")
node=$(command -v node)
work=$(mktemp -d /var/tmp/wip-browser.XXXXXX)
cleanup() {
  local status=$? evidence
  if [[ -s $work/resources ]]; then
    if [[ -n ${WIP_BROWSER_RESOURCES:-} ]]; then
      cp -- "$work/resources" "$WIP_BROWSER_RESOURCES" || status=1
    else
      cat "$work/resources"
    fi
  elif ((status == 0)); then
    echo "Missing browser resource report" >&2
    status=1
  fi
  if [[ -n $(find "$work/screens" -maxdepth 1 -name '*.png' -print -quit) ]]; then
    if [[ -n $evidence_root ]]; then
      mkdir -p -- "$evidence_root"
      evidence=$(mktemp -d "$evidence_root/run.XXXXXX")
    else
      evidence=$(mktemp -d /var/tmp/wip-evidence.XXXXXX)
    fi
    if cp -a -- "$work/screens/." "$evidence/"; then
      echo "Screenshots: $evidence"
    else
      echo "Screenshot copy failed" >&2
      status=1
    fi
  fi
  rm -rf -- "$work"
  exit "$status"
}
trap cleanup EXIT
mkdir "$work"/{config,data,run,cache,screens}
bwrap --unshare-pid --unshare-net --die-with-parent --ro-bind / / --bind "$work" "$work" \
  --dev /dev --proc /proc --chdir "$work" --setenv HOME "$work" \
  --setenv WIP_BROWSER_PARENT_NET "$(readlink /proc/self/ns/net)" \
  --unsetenv DBUS_SESSION_BUS_ADDRESS --unsetenv DISPLAY --unsetenv WAYLAND_DISPLAY \
  --setenv XDG_CONFIG_HOME "$work/config" --setenv XDG_DATA_HOME "$work/data" \
  --setenv XDG_RUNTIME_DIR "$work/run" --setenv XDG_CACHE_HOME "$work/cache" \
  --setenv TMPDIR "$work" --setenv GOTMPDIR "$work" \
  -- /usr/bin/time -v -o "$work/resources" "$node" "$script_dir/dashboard.mjs" "$binary" "$prefix" "$firefox" "$mode" "$selected" "$capture" &
child=$!
cancel() {
  trap - TERM INT HUP
  kill -TERM "$child" 2>/dev/null || true
  wait "$child" 2>/dev/null || true
  exit "$1"
}
trap 'cancel 143' TERM
trap 'cancel 130' INT
trap 'cancel 129' HUP
wait "$child"
