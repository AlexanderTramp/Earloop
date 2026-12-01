#!/usr/bin/env bash
# Start a complete first-run test without touching the normal data directory.
set -euo pipefail

cd "$(dirname "$0")/.."
test_dir="$(mktemp -d "${TMPDIR:-/tmp}/earloop-first-run.XXXXXX")"
printf '本次测试的数据目录：%s\n' "$test_dir"
printf '退出后可用 go -C "%s" run . -data-dir "%s" 测试继续准备。\n' "$PWD" "$test_dir"
exec go run . -data-dir "$test_dir"
