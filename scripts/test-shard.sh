#!/usr/bin/env bash
# Runs one slice of the test suite under the race detector, so CI can run the
# slices side by side. Usage: scripts/test-shard.sh INDEX TOTAL (INDEX is 0-based).
#
# internal/desktop holds nearly all the test time (hundreds of small headless UI
# tests), so its tests are dealt out by name, one every TOTAL. Every other
# package is small and runs with slice 0.
set -euo pipefail

cd "$(dirname "$0")/.."

index=${1:?usage: test-shard.sh INDEX TOTAL}
total=${2:?usage: test-shard.sh INDEX TOTAL}
heavy=./internal/desktop

if ((index == 0)); then
  others=$(go list ./... | grep -v '/internal/desktop$')
  # shellcheck disable=SC2086 # one argument per package
  go test -race -timeout 20m $others
fi

names=$(go test -list '^Test' "$heavy" | grep '^Test' | sort |
  awk -v index_="$index" -v total_="$total" '(NR - 1) % total_ == index_' |
  paste -sd'|' -)
if [[ -z "$names" ]]; then
  echo "No desktop tests fall in slice $index of $total."
  exit 0
fi
go test -race -timeout 20m -run "^(${names})\$" "$heavy"
