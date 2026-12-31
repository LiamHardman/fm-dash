#!/usr/bin/env bash
# Runs every Go test under the race detector, several test processes at a time.
#
# The tests of the main package swap package globals (storage, caches, config), so they cannot
# use t.Parallel() and `go test -race ./...` runs them one by one on a single core. Processes
# share no globals: this deals the tests out into batches and keeps JOBS of them running.
# New tests are picked up by themselves.
#
#   JOBS=4 BATCHES=16 scripts/go-test-race.sh
set -euo pipefail

cd "$(dirname "$0")/../src/api"
export CGO_ENABLED=1 GOEXPERIMENT="${GOEXPERIMENT:-jsonv2}"
jobs="${JOBS:-4}"
batches="${BATCHES:-16}"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
export RACE_WORK="$work"

go test -race -c -o "$work/api.test" .

# Assigned first, not piped, so that a failure to list or an empty list stops the script.
listed="$(DATASETS_DIR="$work/list.data" "$work/api.test" -test.list '.*' 2>"$work/list.log")" ||
  { cat "$work/list.log"; exit 1; }
tests="$(grep -E '^(Test|Example|Fuzz)' <<<"$listed")"
awk -v n="$batches" -v dir="$work" '
  { b = (NR - 1) % n; list[b] = list[b] (list[b] == "" ? "" : "|") $0 }
  END { for (b in list) print "^(" list[b] ")$" > (dir "/batch-" b ".run") }
' <<<"$tests"
echo "$(wc -l <<<"$tests") tests in $batches batches, $jobs at a time"

run_batch() {
  local run="$1" log="${1%.run}.log" status=0 start=$SECONDS
  mkdir "${1%.run}.data" # or all of them would write to ./datasets
  DATASETS_DIR="${1%.run}.data" "$RACE_WORK/api.test" -test.paniconexit0 -test.timeout=20m -test.run "$(cat "$run")" \
    >"$log" 2>&1 || status=$?
  if ((status == 0)); then
    echo "ok   $(basename "$run" .run) $((SECONDS - start))s"
  else
    # One write, so that batches failing together do not mix their output.
    echo "FAIL $(basename "$run" .run) (exit $status)
$(cat "$log")"
    return 1
  fi
}
export -f run_batch

failed=0
printf '%s\0' "$work"/batch-*.run | xargs -0 -n1 -P "$jobs" bash -c 'run_batch "$1"' _ || failed=1

# The other packages are small.
others="$(go list ./... | grep -vx "$(go list .)")"
# shellcheck disable=SC2086 # one argument per package
go test -race -timeout=20m $others || failed=1

exit "$failed"
