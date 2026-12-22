#!/usr/bin/env bash
# Fails if total statement coverage is below the gate (plan.md D7).
# Only cmd/brennan/main.go (wiring) is excluded; adding an exclusion needs a D row in plan.md.
# Usage: coverage-gate.sh [profile] [minimum-percent]
set -euo pipefail
profile="${1:-coverage.out}"
min="${2:-90}"

if ! [[ "$min" =~ ^[0-9]+(\.[0-9]+)?$ ]]; then
  echo "FAIL: coverage gate '$min' is not a number" >&2
  exit 2
fi
if [[ ! -s "$profile" ]]; then
  echo "FAIL: coverage profile '$profile' is missing or empty" >&2
  exit 1
fi

gated="${profile%.out}.gate.out"
# grep exits 1 when every line is excluded; that still leaves a valid (header-only) profile.
grep -v -E '^github.com/moon127/brennan-toolkit/cmd/brennan/main\.go:' "$profile" > "$gated" || true
total=$(go tool cover -func="$gated" | awk '/^total:/ { sub("%", "", $3); print $3 }')
if [[ -z "$total" ]]; then
  echo "FAIL: no total in coverage profile '$profile'" >&2
  exit 1
fi

awk -v t="$total" -v m="$min" 'BEGIN {
  if (t + 0 < m + 0) { printf "FAIL: coverage %.1f%% is below the %s%% gate\n", t, m; exit 1 }
  printf "coverage %.1f%% (gate %s%%)\n", t, m
}'
