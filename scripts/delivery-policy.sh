#!/usr/bin/env bash
# Given successful delivery-source evidence, select full or reduced checks.
set -euo pipefail
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
if (( $# != 7 )); then
  echo 'Usage: delivery-policy.sh SOURCE.json POLICY.json FULL_LOGS VERIFIED.json SOURCE_INPUTS.json DEST_INPUTS.json WIP_BIN' >&2
  exit 2
fi
full() { jq -n --arg reason "$1" '{decision:"full",$reason,reused:[]}'; exit 0; }

# The live source guard must succeed first. Never turn its absence into
# permission to proceed. The other files concern only eligibility for reuse.
jq -se 'length==1 and (.[0].checks|type=="array" and all(.outcome=="passed"))' "$1" >/dev/null
for path in "$2" "$4" "$5" "$6"; do
  if [[ ! -s $path ]] || ! jq -se 'length==1 and (.[0]|type=="object")' "$path" >/dev/null 2>&1; then
    full 'Missing permission or input evidence'
  fi
done
if ! jq -e '.project=="allow" and .plan=="allow" and .full_required==false' "$2" >/dev/null; then
  full "Full verification required or permission incomplete"
fi
for check in go race vet build docs firefox offline embedded; do
  if [[ ! -s $3/$check.command ]] || ! printf '0\n' | cmp -s - "$3/$check.status"; then
    full "Unconfirmed source result for $check"
  fi
done

# Look up the event selected by the live verify view. An unrelated successful
# directory or a changed command, status or baseline cannot supply that result.
scripts=$(cd -- "$(dirname -- "$0")" && pwd -P)
reference=$(bash "$scripts/delivery-result.sh" "$3" "$4")
id=$(jq -er .session_id "$1")
if ! "$7" session-history --session-id "$id" --json |
    jq -e --slurpfile source "$1" --slurpfile policy "$2" --arg logs "$3" --arg ref "$reference" '
      $source[0] as $s | $policy[0].full_check as $check |
      .session_id==$s.session_id and any(.events[];
        .kind=="session-verify" and .event_id==$check.event_id and .revision==$s.revision and
        (.check_report | .revision==$s.revision and .name==$check.name and .outcome=="passed" and
          .source_revision==$s.source.source_revision and .source_digest==$s.source.source_digest and
          (.evidence|index($logs)!=null and index($ref)!=null)))' >/dev/null; then
  full 'Unconfirmed full-check event, input capture or log directory'
fi

jq -es --arg logs "$3" '
  def full($reason): {decision:"full",$reason,reused:[]};
  def reference: type=="string" and test("\\S");
  def known:
    keys==["browser","commands","deps","embedded","overrides","puppeteer","tools"] and
    all(.[]; type=="string" and test("^[0-9a-f]{64}$"));
  .[0] as $report | .[1] as $policy | $policy.full_check as $check |
  if ($policy.consent!="granted" and $policy.consent!="not-required") or
      ($policy.authorization_ref|reference|not) or $policy.session_id!=$report.session_id or
      $policy.revision!=$report.revision or $policy.review_id!=$report.review_id or
      $policy.source_digest!=$report.source.source_digest then
    full("Full verification required or permission incomplete")
  elif ($policy.inspection_ref|reference|not) or (.[2]|known|not) or .[2]!=.[3] or .[2]!=.[4] then
    full("Verification inputs unknown or different")
  elif any($report.checks[]; .name==$check.name and .event_id==$check.event_id) then
    {decision:"reduced",reason:"Permission and equivalent inputs confirmed",
      authorization_ref:$policy.authorization_ref,inspection_ref:$policy.inspection_ref,
      reused:[("go","race","vet","firefox","offline","embedded") as $item |
        {check:$item,name:$check.name,event_id:$check.event_id,outcome:"passed",result:($logs+"/"+$item+".status")}]}
  else full("Full verification result does not match the reviewed checks") end
' "$1" "$2" "$4" "$5" "$6"
