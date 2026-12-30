# Called with stderr redirected to the private parser log.
go_results() {
  local log=$1 report=$2
  jq -Rnc -L "$script_dir" -f "$script_dir/go-results.jq" "$log" --args "${@:3}" > "$report"
}

go_diagnostics() {
  jq -er -L "$script_dir" --rawfile stderr "${2:-/dev/null}" '
    include "diagnostics";
    [($stderr | first_cause) // empty] as $causes |
    if .diagnostics == .problems then $causes + .diagnostics else .diagnostics + $causes end |
    if length == 0 then ["no failed events"] else . end | display
  ' "$1" ||
    printf '  No diagnostic from Go parser; see private log\n'
}

plain_diagnostics() {
  if [[ ! -s $1 ]]; then
    echo '  empty log'
    return
  fi
  jq -Rnr -L "$script_dir" 'include "diagnostics"; [inputs] | join("\n") | first_cause | [ . // "no useful diagnostic" ] | display' "$1" ||
    echo '  diagnostic parser failed'
}
