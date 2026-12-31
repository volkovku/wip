#!/usr/bin/env bash
set -euo pipefail
export TMPDIR=/var/tmp GOTMPDIR=/var/tmp
git status --short
git diff --check
git diff --cached --check
unformatted=$(git ls-files -co --exclude-standard -z -- '*.go' | xargs -0 -r gofmt -l)
if [[ -n $unformatted ]]; then
  echo "$unformatted"
  exit 1
fi
for file in AGENTS.md GLOSSARY.md docs/{TASKS,INSTALL,TRANSLATION,WORKFLOW}.md docs/tasks/WIP-{59-firefox-regression,65-verification,73-verification-output}.md docs/tasks/WIP-{77..84}-*.md; do
  while IFS= read -r link; do
    path=${link:2:-1}
    path=${path%%#*}
    if [[ -n $path && $path != *://* && ! -e $(dirname "$file")/$path ]]; then
      echo "$file missing $path"
      exit 1
    fi
  done < <(rg --only-matching '\]\([^)]+\)' "$file")
done
rg -q 'WIP-65.*tasks/WIP-65-verification.md' docs/TASKS.md
rg -q '^# WIP-65 ' docs/tasks/WIP-65-verification.md
rg -q 'WIP-73.*tasks/WIP-73-verification-output.md' docs/TASKS.md
rg -q '^# WIP-73 ' docs/tasks/WIP-73-verification-output.md
for number in {77..84}; do
  file=(docs/tasks/WIP-"$number"-*.md)
  [[ ${#file[@]} == 1 && -f $file ]]
  rg -Fq "](${file#docs/})" docs/TASKS.md
  rg -q "^# WIP-$number " "$file"
done
