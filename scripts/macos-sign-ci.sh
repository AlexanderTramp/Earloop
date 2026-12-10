#!/usr/bin/env bash
# Imports MACOS_CERTIFICATE into a temporary keychain on a GitHub Actions
# macOS runner, then leaves codesign able to use it for this job. Local
# packaging does not run this script.
#
# No signing variables: exit 0 (the package stays ad hoc). Any subset of the
# four variables: exit 1. This script does not sign and does not fall back.
set -euo pipefail

cd "$(dirname "$0")/.."
# shellcheck source=scripts/macos-sign.sh
source ./scripts/macos-sign.sh

status=$(macos_sign_ci_status) || exit 1
if [[ "$status" == "unconfigured" ]]; then
  exit 0
fi
if [[ "$status" != "ready" ]]; then
  echo "Unexpected signing configuration status." >&2
  exit 1
fi
if [[ "${GITHUB_ACTIONS:-}" != "true" ]]; then
  echo "Refusing to import a signing certificate outside GitHub Actions." >&2
  exit 1
fi
if [[ -z "${RUNNER_TEMP:-}" ]]; then
  echo "RUNNER_TEMP is unset, so there is no job temporary directory for the signing keychain." >&2
  exit 1
fi

keychain="$RUNNER_TEMP/signing.keychain-db"
p12="$RUNNER_TEMP/certificate.p12"
password=$(openssl rand -base64 24)
trap 'rm -f "$p12"' EXIT

security create-keychain -p "$password" "$keychain"
security set-keychain-settings -lut 21600 "$keychain"
security unlock-keychain -p "$password" "$keychain"
printf '%s' "$MACOS_CERTIFICATE" | base64 --decode > "$p12"
security import "$p12" -k "$keychain" -P "$MACOS_CERTIFICATE_PASSWORD" -T /usr/bin/codesign
rm -f "$p12"
security set-key-partition-list -S apple-tool:,apple: -s -k "$password" "$keychain"
security list-keychains -d user -s "$keychain" login.keychain
