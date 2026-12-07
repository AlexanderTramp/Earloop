#!/usr/bin/env bash
# Builds Earloop.app for one processor and its disk image (.dmg) into build/.
# Usage: scripts/package-macos.sh [arm64|amd64]   (default: arm64)
set -euo pipefail

cd "$(dirname "$0")/.."

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "Packaging Earloop.app requires macOS." >&2
  exit 1
fi

arch="${1:-arm64}"
case "$arch" in
  arm64) label="arm64" ;;
  amd64) label="x86_64" ;;
  *)
    echo "Unknown processor '$arch': use arm64 or amd64." >&2
    exit 1
    ;;
esac

version=$(./scripts/version.sh)
source ./scripts/package-translation.sh
source ./scripts/package-update.sh
stage_translation "darwin-$arch" llama-server

go tool mygo build -platform "darwin/$arch" -sign=-

codesign --verify --deep --strict "build/darwin-$arch/Earloop.app"

image="Earloop-${version}${edition_suffix}-macos-${label}.dmg"
mv "build/darwin-$arch/earloop-${version}-${arch}.dmg" "build/$image"
hdiutil verify "build/$image" > /dev/null
collect_update_files "build/darwin-$arch"

(
  cd build
  shasum -a 256 "$image" > "$image.sha256"
)

printf 'Packaged build/%s\n' "$image"
