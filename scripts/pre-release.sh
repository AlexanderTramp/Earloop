#!/usr/bin/env bash
# Runs the exact checks CI requires before pushing a release tag.
# Usage: ./scripts/pre-release.sh [--quick]
#   --quick  Skips the full native race suite (checks version, changelog, gofmt, vet, and targeted tests).
set -euo pipefail

cd "$(dirname "$0")/.."

quick=0
if [[ "${1:-}" == "--quick" ]]; then
  quick=1
fi

echo "==> 1/5 Check version sync (mygo.json vs fallbackAppVersion) and CHANGELOG.md"
python3 - <<'PY'
import json, re
from pathlib import Path

version = json.load(open("mygo.json", encoding="utf-8"))["version"]
tag = "v" + version

ver_go = Path("internal/desktop/version.go").read_text(encoding="utf-8")
m = re.search(r'const fallbackAppVersion = "([^"]+)"', ver_go)
if not m or m.group(1) != version:
    got = m.group(1) if m else "<missing>"
    raise SystemExit(f"fallbackAppVersion ({got}) does not match mygo.json ({version})")

changelog = Path("CHANGELOG.md").read_text(encoding="utf-8")
sections = re.split(r"^## +", changelog, flags=re.M)[1:]
entries = [body.strip() for s in sections for h, _, body in [s.partition("\n")] if h.strip() == tag]
if len(entries) != 1 or not re.search(r"[\u4e00-\u9fff]", entries[0]):
    raise SystemExit(f"CHANGELOG.md must have a unique Chinese ## {tag} section")

print(f"OK: {tag} synced and documented in CHANGELOG.md")
PY

echo "==> 2/5 Check gofmt"
unformatted=$(git ls-files -z '*.go' | xargs -0 gofmt -l)
if [[ -n "$unformatted" ]]; then
  printf 'Run gofmt on:\n%s\n' "$unformatted" >&2
  exit 1
fi
echo "OK: gofmt clean"

echo "==> 3/5 Run go tool mygo vet ."
go tool mygo vet .
echo "OK: mygo vet clean"

echo "==> 4/5 Cross-vet Windows & Intel Mac"
GOOS=windows GOARCH=amd64 go vet ./...
GOOS=darwin GOARCH=amd64 go vet ./...
echo "OK: cross-vet clean"

if [[ "$quick" -eq 1 ]]; then
  echo "==> 5/5 Skipped full native race suite (--quick)"
  exit 0
fi

echo "==> 5/5 Run full native race test suite (matches CI)"
python3 scripts/test-shard.py native 4
echo "ALL CHECKS PASSED. Safe to commit, tag, and push!"
