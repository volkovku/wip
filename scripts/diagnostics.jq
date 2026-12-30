# Restrict every field to printable ASCII before applying byte limits.
def clip($limit):
  gsub("[^ -~]"; "?") |
  if length > $limit then .[:$limit] + " ... [truncated]" else . end;

def useful_lines:
  split("\n")[] | gsub("^\\s+|\\s+$"; "") |
  select(length > 0 and
    (test("^(=== |--- (PASS|FAIL|SKIP):|PASS($| )|FAIL($|\\s)|ok\\s|\\?\\s|# |\\[.*\\]$)") | not));

def error_line:
  test("error|fail|panic|fatal|invalid|undefined|denied|cannot|mismatch|expected|timeout|wrong|bad|short|missing"; "i");

def first_cause:
  [useful_lines] | (map(select(error_line)) | first) // first;

def display:
  . as $messages |
  ($messages[:3][] | "  " + clip(1200)),
  (if length > 3 then "  \(length - 3) omitted" else empty end);
