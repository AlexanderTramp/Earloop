#!/usr/bin/env bash
# Builds Earloop.app for one processor and its disk image (.dmg) into build/.
# Usage: scripts/package-macos.sh [arm64|amd64]   (default: arm64)
#
# With EARLOOP_MACOS_SIGN_IDENTITY and EARLOOP_MACOS_TEAM_ID unset, the build
# stays ad hoc. Set both to a Developer ID Application identity to sign the
# app, the disk image and the update archive with that same identity. A
# partial or wrong configuration fails; it is not replaced with ad hoc.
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
bundle_id=$(python3 -c 'import json; print(json.load(open("mygo.json", encoding="utf-8"))["identifier"])') || exit 1
if [[ -z "$bundle_id" ]]; then
  echo "mygo.json has no bundle identifier." >&2
  exit 1
fi
source ./scripts/package-translation.sh
source ./scripts/package-offline-speech.sh
source ./scripts/package-update.sh
source ./scripts/macos-sign.sh
stage_translation "darwin-$arch" llama-server
stage_offline_speech "darwin-$arch"

identity=$(macos_sign_identity) || exit 1
if [[ "$identity" == "-" ]]; then
  macos_sign_warn_unconfigured
else
  macos_sign_note_configured "$identity"
fi

go tool mygo build -platform "darwin/$arch" -sign "$identity"

app="build/darwin-$arch/Earloop.app"
if [[ "$identity" == "-" ]]; then
  codesign --verify --deep --strict "$app"
else
  macos_sign_verify_app "$app" "$bundle_id" || exit 1
fi

# MyGo writes earloop-<version>-<goarch>.dmg, then the update archive
# earloop-<version>-darwin-<goarch>.tar.gz (gzip; root entry Earloop.app).
image="Earloop-${version}-macos-${label}.dmg"
mv "build/darwin-$arch/earloop-${version}-${arch}.dmg" "build/$image"
hdiutil verify "build/$image" > /dev/null
if [[ "$identity" != "-" ]]; then
  macos_sign_verify_dmg "build/$image" || exit 1
fi
collect_update_files "build/darwin-$arch"
if [[ "$identity" != "-" ]]; then
  archive="build/earloop-${version}-darwin-${arch}.tar.gz"
  if [[ -f "$archive" ]]; then
    macos_sign_verify_update_archive "$archive" "$bundle_id" || exit 1
  elif [[ -n "${MYGO_UPDATER_PRIVATE_KEY:-}" ]]; then
    echo "MYGO_UPDATER_PRIVATE_KEY is set but ${archive} is missing." >&2
    exit 1
  else
    echo "No update archive was written. Set MYGO_UPDATER_PRIVATE_KEY to publish an update signed with this identity." >&2
  fi
fi

(
  cd build
  shasum -a 256 "$image" > "$image.sha256"
)

printf 'Packaged build/%s\n' "$image"
