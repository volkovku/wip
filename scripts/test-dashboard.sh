#!/usr/bin/env bash
# Run only in a private network namespace. The local service uses a socket
# shared across data directories, so XDG overrides alone are insufficient.
set -euo pipefail
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
umask 077
script_dir=$(cd -- "$(dirname -- "$0")" && pwd -P)
binary=$(realpath -e -- "${1:-./wip}")
prefix=$(realpath -e -- "${WIP_BROWSER_PREFIX:?Set WIP_BROWSER_PREFIX to the Puppeteer installation prefix}")
firefox=$(realpath -e -- "${WIP_FIREFOX:-$(command -v firefox)}")
node=$(command -v node)
work=$(mktemp -d /var/tmp/wip-browser.XXXXXX)
cleanup() {
  if [[ -n ${evidence:-} ]]; then
    cp -a -- "$work/screens/." "$evidence/" || echo "Screenshot copy failed" >&2
  fi
  rm -rf -- "$work"
}
trap cleanup EXIT
mkdir "$work"/{config,data,run,cache,screens}
if [[ -n ${WIP_BROWSER_EVIDENCE:-} ]]; then
  mkdir -p -- "$WIP_BROWSER_EVIDENCE"
  evidence=$(mktemp -d "$WIP_BROWSER_EVIDENCE/run.XXXXXX")
  echo "Screenshots: $evidence"
fi
bwrap --unshare-net --die-with-parent --ro-bind / / --bind "$work" "$work" \
  --dev /dev --proc /proc --chdir "$work" --setenv HOME "$work" \
  --setenv WIP_BROWSER_PARENT_NET "$(readlink /proc/self/ns/net)" \
  --unsetenv DBUS_SESSION_BUS_ADDRESS --unsetenv DISPLAY --unsetenv WAYLAND_DISPLAY \
  --setenv XDG_CONFIG_HOME "$work/config" --setenv XDG_DATA_HOME "$work/data" \
  --setenv XDG_RUNTIME_DIR "$work/run" --setenv XDG_CACHE_HOME "$work/cache" \
  --setenv TMPDIR "$work" --setenv GOTMPDIR "$work" \
  -- "$node" "$script_dir/dashboard.mjs" "$binary" "$prefix" "$firefox"
