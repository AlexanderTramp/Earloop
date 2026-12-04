#!/usr/bin/env bash
# Prints the app version from mygo.json, after checking it is a semantic version.
set -euo pipefail

cd "$(dirname "$0")/.."

case "$(uname -s)" in
  MINGW* | MSYS* | CYGWIN*) python_command=python ;;
  *) python_command=python3 ;;
esac

"${EARLOOP_PYTHON:-$python_command}" - <<'PY'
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
