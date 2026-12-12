# Task ui-race-<n>'s shell: the ui package under the race detector on Windows, shuffled, where a pty test once
# hung under load. Called as ui-race.sh <runs>. Red when the race detector is off, on any failure, on any skip (a
# row that skips on Windows proves nothing there), and on a run that ran no test.
# Each failed or skipped run of a test is printed whole, its t.Fatalf screen included, and a test that never ended
# is printed with the package's own output, since -timeout ends the binary with every goroutine dumped.
set -o pipefail
runs=${1:?runs}
if [ "$(go env CGO_ENABLED)" != 1 ]; then
  echo "the race detector is off on this runner"
  exit 1
fi
events="$RUNNER_TEMP/ui-race.json"
GOTRACEBACK=all go test -json -race -shuffle=on -count="$runs" -timeout 8m ./ui > "$events" || status=$?
count() { jq -R -n --arg a "$1" '[inputs | fromjson? | select(.Test != null and .Action == $a)] | length' "$events" | tr -d '\r'; }
passed=$(count pass)
failed=$(count fail)
skipped=$(count skip)
jq -R -n -r 'reduce (inputs | fromjson? | select(.Test != null)) as $e ({buf: {}, out: []};
    ($e.Package + " " + $e.Test) as $k
    | if $e.Action == "run" then .buf[$k] = []
      elif $e.Action == "output" then .buf[$k] += [$e.Output]
      elif $e.Action == "fail" or $e.Action == "skip" then .out += (.buf[$k] // []) + [$k + " " + $e.Action + "\n"] | del(.buf[$k])
      elif $e.Action == "pass" then del(.buf[$k])
      else . end)
  | .out + [.buf | to_entries[] | select(.value | length > 0) | .key + " did not end:\n" + (.value | join(""))] | join("")' "$events" | tr -d '\r'
jq -R -n -r '[inputs | fromjson? | select(.Test == null and (.Action == "fail" or .Action == "output"))] | .[] | .Package + " " + (.Output // .Action)' "$events" | tr -d '\r'
line="ui -race x$runs: $passed passed, $failed failed, $skipped skipped (exit ${status:-0})"
echo "$line"
echo "$line" >> "$GITHUB_STEP_SUMMARY"
if [ "${status:-0}" -ne 0 ] || [ "$failed" -ne 0 ] || [ "$skipped" -ne 0 ] || [ "$passed" -eq 0 ]; then
  exit 1
fi
