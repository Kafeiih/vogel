#!/usr/bin/env bash
# Reads the CSV that `benchstat -format csv base.txt head.txt` prints on stdin
# and decides whether a pull request regressed memory use. It prints one line
# per regression and exits:
#
#   0  no regression
#   1  at least one benchmark present on both sides allocates more:
#      - allocs/op: a statistically significant increase above 1% or above
#        200 allocs;
#      - B/op: a statistically significant increase above 5%.
#   2  the input holds no benchstat section (benchstat failed or nothing ran),
#      so CI fails closed instead of passing an empty comparison.
#
# sec/op never fails: shared CI runners are too noisy for it. CI shows it in
# the job summary instead. allocs/op and B/op are nearly deterministic, but
# paths through encoding/json or sync.Pool jitter a little (CI saw +0.01%
# allocs/op on unchanged audit code), hence the margins. One more alloc on a
# count under 100 is still above 1%. The 200-alloc cap keeps the 1% from
# hiding thousands of allocs on the largest benchmarks: the worst jitter seen
# was 67 allocs on 2.57M (audit, hook_returns_named_map, depth=128).
#
# benchstat marks an insignificant delta with "~". A significant change from
# zero has no percentage and shows "?"; the median columns decide then. A
# benchmark present on one side only has no delta or P column and is skipped.
# A benchmark name with a comma is quoted, so fields are read from the right.
#
# Usage: benchstat -format csv base.txt head.txt | .github/scripts/bench-gate.sh
set -euo pipefail

awk -F, '
  NF < 2 { next }
  $(NF-1) == "vs base" && $NF == "P" {
    unit = $2
    sections++
    next
  }
  unit != "allocs/op" && unit != "B/op" { next }
  $1 == "geomean" || $NF !~ /^p=/ { next }
  {
    delta = $(NF-1)
    if (delta == "~") next
    old = $(NF-5) + 0
    new = $(NF-3) + 0
    if (new <= old) next
    if (old > 0) {
      pct = (new - old) * 100 / old
      if (unit == "allocs/op" && pct <= 1 && new - old <= 200) next
      if (unit == "B/op" && pct <= 5) next
    }
    print "regression in " unit ": " $0
    regressions++
  }
  END {
    if (sections == 0) {
      print "bench-gate: no benchstat section in the input" > "/dev/stderr"
      exit 2
    }
    if (regressions > 0) exit 1
  }
'
