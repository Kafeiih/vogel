#!/usr/bin/env bash
# Counts how many of the head's benchmarks also have measurements on the base,
# so CI can say how much of a pull request the gate compared when the base
# benchmarks failed. Prints "<compared> <total>".
#
# Only lines with measurements count: name, iteration count, then a value
# (`BenchmarkA-4  1000  100 ns/op ...`). Without -v, go test prints a
# benchmark's name before running it, and when it fails "--- FAIL" follows on
# that same line, so a bare name does not mean the benchmark ran.
#
# Usage: .github/scripts/bench-compared.sh base.txt head.txt
set -euo pipefail

measured() {
  awk '$1 ~ /^Benchmark/ && $2 ~ /^[0-9]+$/ && $3 ~ /^[0-9.e+-]+$/ { print $1 }' "$1" | sort -u
}

total="$(measured "$2" | wc -l)"
both="$(comm -12 <(measured "$1") <(measured "$2") | wc -l)"
echo "$both $total"
