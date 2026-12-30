#!/usr/bin/env bash
# Runs the checks CI requires before pushing a release tag.
# Usage: ./scripts/pre-release.sh [--quick|--full]
#   --quick  Skips tests (checks version, changelog, gofmt, vet).
#   --full   Runs the full native race suite instead of the fast smoke checks.
set -euo pipefail

cd "$(dirname "$0")/.."

mode="smoke"
case "${1:-}" in
  --quick) mode="quick" ;;
  --full) mode="full" ;;
  "") ;;
  *)
    echo "Unknown option: $1 (expected --quick or --full)" >&2
    exit 1
    ;;
esac

echo "==> 1/5 Check version sync (mygo.json vs fallbackAppVersion), CHANGELOG.md and site/index.html"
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

site_html = Path("site/index.html").read_text(encoding="utf-8")
log_match = re.search(r'<section[^>]+id="changelog"[\s\S]*?<article class="log-item">\s*<h3><span>([^<]+)</span><span class="ver-badge">最新</span>', site_html)
if not log_match or log_match.group(1) != tag:
    got = log_match.group(1) if log_match else "<missing>"
    raise SystemExit(f"site/index.html #changelog latest entry ({got}) must match {tag}")

print(f"OK: {tag} synced in version.go, CHANGELOG.md and site/index.html")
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

case "$mode" in
  quick)
    echo "==> 5/5 Skipped tests (--quick)"
    exit 0
    ;;
  full)
    echo "==> 5/5 Run full native race test suite (--full)"
    python3 scripts/test-shard.py native 4
    ;;
  smoke)
    echo "==> 5/5 Run critical core package and desktop smoke tests (matches CI)"
    packages=()
    while IFS= read -r pkg; do
      [[ -n "$pkg" ]] && packages+=("$pkg")
    done < <(go list ./... | grep -v '/internal/desktop$')
    go test -timeout 5m "${packages[@]}"
    python3 scripts/test-shard.py smoke
    ;;
esac
echo "ALL CHECKS PASSED. Safe to commit, tag, and push!"
