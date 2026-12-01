#!/usr/bin/env bash
# Losslessly compresses the real app captures in docs/screenshots/*.png.
# Requires ImageMagick (`brew install imagemagick`).
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
out="$root/docs/screenshots"

command -v magick >/dev/null || { echo "需要 ImageMagick：brew install imagemagick" >&2; exit 1; }

shopt -s nullglob
screenshots=("$out"/*.png)
if ((${#screenshots[@]} == 0)); then
  echo "未找到截图：$out" >&2
  exit 1
fi

temp="$(mktemp -d)"
trap 'rm -rf "$temp"' EXIT
for png in "${screenshots[@]}"; do
  compressed="$temp/$(basename "$png")"
  magick "$png" -strip -define png:compression-level=9 "$compressed"
  mv "$compressed" "$png"
done
du -sh "$out"
