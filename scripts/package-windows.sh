#!/usr/bin/env bash
# Builds the Windows (x86-64) installer into build/. MyGo makes it with NSIS:
# on macOS install it with `brew install makensis`, on Debian or Ubuntu with
# `apt install nsis`; Windows needs nothing, MyGo fetches NSIS there.
set -euo pipefail

cd "$(dirname "$0")/.."

case "$(uname -s)" in
  MINGW* | MSYS* | CYGWIN*) ;;
  *)
    if ! command -v makensis > /dev/null; then
      echo "Building the Windows installer needs NSIS (makensis)." >&2
      exit 1
    fi
    ;;
esac

version=$(./scripts/version.sh)
source ./scripts/package-translation.sh
source ./scripts/package-offline-speech.sh
source ./scripts/package-update.sh
stage_translation windows-amd64 llama-server.exe
stage_offline_speech windows-amd64

go tool mygo build -platform windows/amd64

installer="Earloop-${version}-windows-x86_64-setup.exe"
mv "build/windows-amd64/earloop-setup-${version}-amd64.exe" "build/$installer"
collect_update_files build/windows-amd64

(
  cd build
  if command -v sha256sum > /dev/null; then
    sha256sum "$installer" > "$installer.sha256"
  else
    shasum -a 256 "$installer" > "$installer.sha256"
  fi
)

printf 'Packaged build/%s\n' "$installer"
