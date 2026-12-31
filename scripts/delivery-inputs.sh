#!/usr/bin/env bash
# From the wip checkout, print the verification input identities. An unknown
# input makes the capture unusable for reduction.
set -euo pipefail
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
if (( $# > 1 )); then echo 'Usage: delivery-inputs.sh [COMPANION_ROOT]' >&2; exit 2; fi

# Keep successful probes comparable even when another requires a full run.
# The policy accepts only the seven complete digests, without extra fields.
runtime=internal/server/libre/assets/runtime.tar.gz
extra=()
if ! git ls-files --others --ignored --exclude-standard -z | cmp -s - <(printf '%s\0' "$runtime"); then
  extra+=(--arg ignored unknown)
fi
if (( $# )) && ! git -C "$1" ls-files --others --ignored --exclude-standard -z | cmp -s - /dev/null; then
  extra+=(--arg companion_ignored unknown)
fi

# Never persist paths from go env, raw flags or values of environment overrides.
hash() { sha256sum | cut -d' ' -f1; }
embedded=$(hash < "$runtime") || embedded=unknown
overrides=$(
  for key in GOFLAGS GOENV GOWORK GOTOOLCHAIN GOEXPERIMENT GODEBUG GORACE CGO_ENABLED CC CXX \
    CGO_CFLAGS CGO_LDFLAGS LD_LIBRARY_PATH NODE_OPTIONS NODE_PATH WIP_FIREFOX WIP_BROWSER_PREFIX \
    PATH LANG LC_ALL TZ TMPDIR GOTMPDIR; do
    printf '%s=%s\0' "$key" "${!key-}"
  done | hash
)
# Match verify.sh. Unresolved workspace and replacement dependencies require
# the full suite, even when two directories have identical go.mod files.
export GOENV=off GOFLAGS= GOMAXPROCS=4
dependencies() {
  local workspace modules
  workspace=$(go env GOWORK) || return 1
  [[ -z $workspace || $workspace == off ]] || return 1
  go mod verify >/dev/null || return 1
  modules=$(go list -mod=readonly -m -f '{{if .Replace}}replacement{{else}}{{.Path}} {{.Version}} {{.Sum}}{{end}}' all) || return 1
  [[ -n $modules && $'\n'$modules$'\n' != *$'\nreplacement\n'* ]] || return 1
  sha256sum go.mod go.sum && printf '%s\n' "$modules"
}
deps=$(dependencies | hash) || deps=unknown
tools=$({
  sha256sum "$(command -v go)" "$(command -v node)" &&
  go version && node --version &&
  go env GOOS GOARCH GOAMD64 GOROOT GOMODCACHE GOTOOLCHAIN CGO_ENABLED CC CXX GOEXPERIMENT
} | hash) || tools=unknown
browser=$({
  firefox=$(realpath -e -- "${WIP_FIREFOX:-$(command -v firefox)}") &&
  sha256sum "$firefox" "$(dirname "$firefox")/libxul.so" &&
  "$firefox" --version
} | hash) || browser=unknown
prefix=${WIP_BROWSER_PREFIX:-}
puppeteer=$({
  [[ -n $prefix ]] &&
  jq -e '.version=="26.3.0"' "$prefix/node_modules/puppeteer-core/package.json" >/dev/null &&
  tar -C "$prefix" --create --sort=name --mtime=@0 --owner=0 --group=0 node_modules
} | hash) || puppeteer=unknown
commands=$(sha256sum scripts/{verify.sh,results.sh,check-docs.sh,test-dashboard.sh,dashboard.mjs} | hash) || commands=unknown
jq -n --arg embedded "$embedded" --arg deps "$deps" --arg tools "$tools" --arg browser "$browser" \
  --arg puppeteer "$puppeteer" --arg overrides "$overrides" --arg commands "$commands" \
  "${extra[@]}" '$ARGS.named'
