#!/usr/bin/env bash
# Prints the app version from mygo.json, after checking it is a semantic version.
set -euo pipefail

cd "$(dirname "$0")/.."

python3 - <<'PY'
import json
import re

with open("mygo.json", encoding="utf-8") as file:
    version = json.load(file)["version"]
if not isinstance(version, str) or not re.fullmatch(
    r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?",
    version,
):
    raise SystemExit("mygo.json must contain a semantic version.")
print(version)
PY
