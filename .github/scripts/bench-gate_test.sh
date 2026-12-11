#!/usr/bin/env bash
# Tests bench-gate.sh against benchstat CSV shaped like the real output of
# golang.org/x/perf/cmd/benchstat -format csv. The CI workflow runs it before
# trusting the script to pass or fail a pull request's benchmarks.
#
# Usage: .github/scripts/bench-gate_test.sh
set -euo pipefail

script="$(dirname "${BASH_SOURCE[0]}")/bench-gate.sh"
failures=0

# section UNIT ROWS... prints one benchstat CSV section for UNIT.
section() {
  local unit="$1"
  shift
  printf ',old.txt,,new.txt,,,\n'
  printf ',%s,CI,%s,CI,vs base,P\n' "$unit" "$unit"
  printf '%s\n' "$@"
  printf 'geomean,1,,1,,+0.00%%,\n\n'
}

# check WANT_EXIT NAME INPUT [WANT_OUTPUT_SUBSTRING]
check() {
  local want="$1" name="$2" input="$3" grep_for="${4:-}" got=0 out
  out="$(printf '%s' "$input" | "$script" 2>&1)" || got=$?
  if [ "$got" != "$want" ]; then
    echo "FAIL: $name: exit $got, want $want; output:"
    echo "$out"
    failures=$((failures + 1))
    return
  fi
  if [ -n "$grep_for" ] && ! grep -qF -- "$grep_for" <<<"$out"; then
    echo "FAIL: $name: output lacks '$grep_for'; output:"
    echo "$out"
    failures=$((failures + 1))
  fi
}

ns_slower="$(section sec/op 'A-8,1e-07,1%,3e-07,1%,+200.00%,p=0.002 n=6')"
same_b="$(section B/op 'A-8,64,0%,64,0%,~,p=1.000 n=6')"
same_allocs="$(section allocs/op 'A-8,2,0%,2,0%,~,p=1.000 n=6')"

check 0 "no change" "$(section sec/op 'A-8,1e-07,1%,1e-07,1%,~,p=0.818 n=6')
$same_b
$same_allocs"

check 0 "slower ns/op only informs" "$ns_slower
$same_b
$same_allocs"

check 1 "more allocs/op fails" "$ns_slower
$same_b
$(section allocs/op 'A-8,2,0%,3,0%,+50.00%,p=0.002 n=6')" "allocs/op"

check 1 "allocs/op from zero (benchstat prints ?) fails" "$(section allocs/op 'A-8,0,0%,1,0%,?,p=0.002 n=6')" "A-8"

check 0 "allocs/op jitter at or under 1% passes (seen in CI on the audit benchmark)" "$(section allocs/op 'Record_Redaction/hook_returns_named_map_every_key/depth=128/width=10-4,443934,0%,443969.5,0%,+0.01%,p=0.004 n=6' 'B-8,100,0%,101,0%,+1.00%,p=0.002 n=6')"

check 1 "over 200 more allocs on a large count fails even under 1%" "$(section allocs/op 'A-8,443934,0%,444500,0%,+0.13%,p=0.002 n=6')" "A-8"

check 0 "exactly 200 more allocs under 1% passes" "$(section allocs/op 'A-8,100000,0%,100200,0%,+0.20%,p=0.002 n=6')"

check 1 "201 more allocs under 1% fails" "$(section allocs/op 'A-8,100000,0%,100201,0%,+0.20%,p=0.002 n=6')"

check 0 "jitter on the largest benchmark stays under the 200 cap" "$(section allocs/op 'A-8,2.57154e+06,0%,2.571607e+06,0%,+0.00%,p=0.002 n=6')"

check 1 "one more alloc on a small count fails" "$(section allocs/op 'A-8,24,0%,25,0%,+4.17%,p=0.002 n=6')"

check 0 "fewer allocs/op passes" "$(section allocs/op 'A-8,3,0%,2,0%,-33.33%,p=0.002 n=6')"

check 0 "insignificant allocs/op change passes" "$(section allocs/op 'A-8,24,0%,25,4%,~,p=0.180 n=6')"

check 1 "B/op over 5% fails" "$(section B/op 'A-8,100,0%,106,0%,+6.00%,p=0.002 n=6')" "B/op"

check 0 "B/op at 5% passes" "$(section B/op 'A-8,100,0%,105,0%,+5.00%,p=0.002 n=6')"

check 1 "B/op from zero fails" "$(section B/op 'A-8,0,0%,16,0%,?,p=0.002 n=6')"

check 0 "benchmark only on one side is not compared" "$(section allocs/op 'OnlyNew-8,,,1,0%' 'OnlyOld-8,3,0%,,')"

check 1 "quoted name with commas is read from the right" "$(section allocs/op '"Z,a,b-8",1,0%,2,0%,+100.00%,p=0.002 n=6')" '"Z,a,b-8"'

check 1 "one regression among many fails" "$(section allocs/op 'A-8,2,0%,2,0%,~,p=1.000 n=6' 'B-8,5,0%,6,0%,+20.00%,p=0.002 n=6')" "B-8"

check 1 "B/op in scientific notation" "$(section B/op 'A-8,1.2e+06,0%,1.5e+06,0%,+25.00%,p=0.002 n=6')"

check 1 "significant row with unequal sample counts" "$(section allocs/op 'A-8,0,∞,3,0%,?,p=0.024 n=3+6')"

check 0 "single samples are never significant" "$(section allocs/op 'A-8,0,∞,3,∞,~,p=1.000 n=1')"

check 1 "name with doubled quotes and a comma" "$(section allocs/op '"""Q,x""-8",1,0%,2,0%,+100.00%,p=0.002 n=6')" 'Q,x'

check 0 "other units are ignored" "$(section MB/s 'A-8,10,0%,5,0%,-50.00%,p=0.002 n=6')
$same_allocs"

check 1 "preamble and blank lines between sections, as benchstat prints them" "goos: linux
goarch: amd64
pkg: github.com/kafeiih/vogel/audit

$same_b

$(section allocs/op 'A-8,2,0%,3,0%,+50.00%,p=0.002 n=6')
" "A-8"

check 2 "empty input fails closed" ''

check 2 "input without a benchstat section fails closed" $'pkg: x\nnot csv\n'

if [ "$failures" -gt 0 ]; then
  exit 1
fi
echo "bench-gate.sh: OK"
