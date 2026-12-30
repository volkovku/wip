include "diagnostics";

# A parent or package failure adds information only if it has its own cause.
def failures:
  . as $report |
  [
    (.failedBuilds | keys_unsorted[] | . as $path |
      ($report.buildOutput[$path] // "" | first_cause) as $cause |
      ($path | clip(260)) + ": " + ($cause // "build failed")),
    (.failedTests | keys_unsorted[] | . as $pkg |
      ($report.failedTests[$pkg] | keys_unsorted) as $tests |
      $tests[] as $test |
      any($tests[]; . != $test and ($test == "" or startswith($test + "/"))) as $parent |
      (($report.errors[$pkg][$test] // "" | first_cause) //
        ($report.output[$pkg][$test] // "" | first_cause | if . != null and ($parent and (error_line | not)) then null else . end)) as $cause |
      select($cause != null or ($parent | not)) |
      ($pkg | clip(200)) + (if $test == "" then "" else "/" + ($test | clip(300)) end) +
      ": " + ($cause // "failed"))
  ];

def unfinished_tests($pkg):
  reduce (.packages[$pkg].tests | keys_unsorted[]) as $test (.;
    .problems += ["unfinished test: " + $pkg + "/" + $test]) |
  .packages[$pkg].tests = {};

# Input is one go test -json event per line. Package streams may interleave.
def observe($event):
  $event.Package as $pkg | $event.Test as $test | $event.Action as $action |
  if $action == "build-fail" then .failedBuilds[$event.ImportPath] = true
  elif $action == "build-output" then .buildOutput[$event.ImportPath] += $event.Output
  elif ($pkg | type) != "string" or $pkg == "" or
       ($test != null and (($test | type) != "string" or $test == "")) then
    .problems += ["invalid Go event"]
  else
    .packages[$pkg] //= {tests:{}, active:false} |
    if $action == "start" and $test == null then
      if .packages[$pkg].active then .problems += ["unfinished package: " + $pkg] | unfinished_tests($pkg) else . end |
      .packages[$pkg] += {active:true, result:null}
    elif $action == "output" then
      if $event.OutputType == "error" or $event.OutputType == "error-continue" then
        .errors[$pkg][$test // ""] += $event.Output
      elif $event.OutputType == "frame" then .
      else .output[$pkg][$test // ""] += $event.Output end |
      if $test == null and ($event.Output | contains("(cached)")) then
        .packages[$pkg].cached = true
      else . end
    elif $action == "run" and $test != null then
      if .packages[$pkg].active | not then .problems += ["missing package start: " + $pkg]
      elif .packages[$pkg].tests[$test] then .problems += ["unfinished test: " + $pkg + "/" + $test]
      else .packages[$pkg].tests[$test] = true end
    elif $action == "pass" or $action == "skip" or $action == "fail" then
      if $action == "fail" then
        if $event.FailedBuild then .failedBuilds[$event.FailedBuild] = true
        else .failedTests[$pkg][$test // ""] = true end
      else . end |
      if $test == null then
        if .packages[$pkg].active then
          unfinished_tests($pkg) |
          .packages[$pkg].active = false |
          .packages[$pkg].result = $action |
          .rows += [[$pkg, null, $action, ($event.Elapsed // "missing")]]
        else .problems += ["unmatched package finish: " + $pkg] end
      elif .packages[$pkg].active and .packages[$pkg].tests[$test] then
        del(.packages[$pkg].tests[$test]) |
        .counts[$action] += 1 |
        .rows += [[$pkg, $test, $action, ($event.Elapsed // "missing")]]
      else .problems += ["unmatched test finish: " + $pkg + "/" + $test] end
    elif $action == "pause" or $action == "cont" or
         $action == "attr" or $action == "artifacts" then .
    else .problems += ["invalid Go action"]
    end
  end;

reduce inputs as $line (
  {packages:{}, rows:[], counts:{pass:0, skip:0}, problems:[], failedTests:{}, failedBuilds:{}, output:{}, errors:{}, buildOutput:{}, plain:""};
  ($line | try fromjson catch null) as $event |
  if ($event | type) == "object" then observe($event)
  else .plain += ($line + "\n") end
) |
reduce (.packages | to_entries[]) as $pkg (.;
  if $pkg.value.cached then .problems += ["cached package: " + $pkg.key]
  elif $pkg.value.result == null then .problems += ["unfinished package: " + $pkg.key]
  else . end |
  unfinished_tests($pkg.key)
) |
if .counts.pass == 0 then .problems += ["missing passing tests"] else . end |
reduce ($ARGS.positional | unique[]) as $expected (.;
  ($expected | split(":")) as [$pkg, $test] |
  if .packages[$pkg].result == "pass" and
     any(.rows[]; .[0] == $pkg and .[1] == $test and .[2] == "pass") then .
  else .problems += ["missing expected pass: " + $expected] end
) |
(failures) as $failures |
(.plain | first_cause) as $plain |
.diagnostics = ($failures + (if .plain == "" then [] else [$plain // "invalid Go JSON"] end)) |
if .diagnostics == [] then .diagnostics = .problems end |
if .diagnostics == [] then .verified = true else .verified = false end |
del(.output, .errors, .buildOutput, .plain, .failedTests, .failedBuilds)
