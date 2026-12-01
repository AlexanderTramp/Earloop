#!/bin/bash
set -euo pipefail
project_dir="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd -- "$project_dir"
if [ ! -f '.local-data/demo/Demo - Fill me in.mp4' ]; then
  python3 scripts/create_demo.py
fi
exec go run . -data-dir .local-data -media '.local-data/demo/Demo - Fill me in.mp4' -subtitle .local-data/demo/demo.srt
