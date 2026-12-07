#!/usr/bin/env bash
# Puts the offline translation runtime into resources/<platform>/ so that
# `go tool mygo dev` shows 离线翻译模型 in the settings and downloads the model.
# Packaging keeps this directory: it moves it aside and restores it afterwards.
# Usage: scripts/dev-translation.sh [darwin-arm64|darwin-amd64|windows-amd64]
#        (default: the platform of this machine)
set -euo pipefail

cd "$(dirname "$0")/.."
source ./scripts/package-translation.sh

if [[ $# -gt 0 ]]; then
  target=$1
else
  case "$(uname -s)-$(uname -m)" in
    Darwin-arm64) target=darwin-arm64 ;;
    Darwin-x86_64) target=darwin-amd64 ;;
    *) echo "Pass the platform: darwin-arm64, darwin-amd64 or windows-amd64." >&2; exit 1 ;;
  esac
fi
server=llama-server
[[ "$target" == windows-* ]] && server=llama-server.exe

fetch_translation_runtime "$target" "$server"

stage="resources/$target/offline-translation"
rm -rf -- "$stage"
mkdir -p "resources/$target"
copy_translation_runtime "$stage" "$server"

printf 'Staged %s. Restart `go tool mygo dev` to use it.\n' "$stage"
