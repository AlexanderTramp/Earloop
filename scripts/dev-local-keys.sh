#!/usr/bin/env bash
# Starts `go tool mygo dev` with provider API keys kept in a local plaintext file
# instead of the system keychain. Development only; never put real keys here.
# Usage: scripts/dev-local-keys.sh [go tool mygo dev arguments...]
set -euo pipefail

cd "$(dirname "$0")/.."

case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*)
    echo "scripts/dev-local-keys.sh requires macOS or a POSIX platform." >&2
    exit 1
    ;;
esac

export EARLOOP_DEV_FILE_KEYS=1
exec go tool mygo dev "$@"
