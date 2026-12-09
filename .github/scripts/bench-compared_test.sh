#!/usr/bin/env bash
# Tests bench-compared.sh. The CI workflow runs it before trusting its count in
# the job summary when the base benchmarks fail.
#
# Usage: .github/scripts/bench-compared_test.sh
set -euo pipefail

script="$(dirname "${BASH_SOURCE[0]}")/bench-compared.sh"
dir="$(mktemp -d)"
trap 'rm -rf "$dir"' EXIT
failures=0

# check WANT NAME BASE HEAD: BASE and HEAD are `go test -bench` outputs.
check() {
  local want="$1" name="$2" got
  printf '%s' "$3" >"$dir/base.txt"
  printf '%s' "$4" >"$dir/head.txt"
  got="$("$script" "$dir/base.txt" "$dir/head.txt")"
  if [ "$got" != "$want" ]; then
    echo "FAIL: $name: got '$got', want '$want'"
    failures=$((failures + 1))
  fi
}

a=$'BenchmarkA-4   \t 1000\t 100 ns/op\t 8 B/op\t 1 allocs/op\n'
b=$'BenchmarkB/sub=1-4   \t 500\t 200 ns/op\t 0 B/op\t 0 allocs/op\n'
head="goos: linux
pkg: m/a
$a$a$b${b}PASS
ok  	m/a	0.1s
"

check "2 2" "every benchmark measured on both sides" "$head" "$head"

check "1 2" "benchmark failed on the base, name on the same line as --- FAIL" \
  "$a"$'BenchmarkB/sub=1-4   \t--- FAIL: BenchmarkB/sub=1-4\n    b_test.go:3: broken\nFAIL\n' "$head"

check "1 2" "benchmark failed on the base, --- FAIL on its own line" \
  "$a"$'--- FAIL: BenchmarkB\n    b_test.go:3: broken\nFAIL\n' "$head"

check "0 2" "base did not compile" $'# m/a\na/a_test.go:3:1: syntax error\nFAIL\tm/a [build failed]\n' "$head"

check "1 1" "a benchmark only on the base is not counted" "$a$b" "$a"

if [ "$failures" -gt 0 ]; then
  exit 1
fi
echo "bench-compared.sh: OK"
