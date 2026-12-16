#!/bin/bash
# Registers this Apple silicon Mac as Earloop's self-hosted GitHub Actions
# runner and installs it as a launchd service.
#
# The runner carries the label "earloop-native". CI sends the native race
# tests to it only when it is online, and never for a pull request from a
# fork; otherwise CI falls back to a hosted macOS runner. Keep this machine
# on a trusted network and do not register it for another public repository.
#
# Usage:
#   ./scripts/setup-macos-runner.sh [--help]
#
# Environment:
#   RUNNER_DIR  Install directory (default: ~/actions-runner-earloop)
#   RUNNER_NAME Runner name shown on GitHub (default: earloop-mac)
#
# Removal:
#   cd "$RUNNER_DIR" && ./svc.sh stop && ./svc.sh uninstall
#   ./config.sh remove --token "$(gh api --method POST \
#     repos/AlexanderTramp/Earloop/actions/runners/remove-token --jq .token)"

set -euo pipefail

runner_dir="${RUNNER_DIR:-$HOME/actions-runner-earloop}"
runner_name="${RUNNER_NAME:-earloop-mac}"
runner_label="earloop-native"

usage() {
  sed -n '2,20p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

fail() {
  echo "error: $*" >&2
  exit 1
}

check_host() {
  [[ "$(uname -s)" == "Darwin" ]] || fail "This script only runs on macOS."
  [[ "$(uname -m)" == "arm64" ]] || fail "This script requires an Apple silicon Mac."
  command -v gh >/dev/null || fail "Install GitHub CLI first: brew install gh"
  command -v curl >/dev/null || fail "curl is required."
  xcode-select -p >/dev/null 2>&1 || fail "Install Xcode Command Line Tools: xcode-select --install"
  gh auth status >/dev/null 2>&1 || fail "Log in to GitHub first: gh auth login"
}

install_runner() {
  local version archive url tmp_dir
  if [[ -x "$runner_dir/config.sh" ]]; then
    return
  fi
  version="$(gh api repos/actions/runner/releases/latest --jq '.tag_name | ltrimstr("v")')"
  archive="actions-runner-osx-arm64-${version}.tar.gz"
  url="https://github.com/actions/runner/releases/download/v${version}/${archive}"
  tmp_dir="$(mktemp -d)"
  echo "Downloading GitHub Actions runner ${version}..."
  curl -fsSL -o "$tmp_dir/$archive" "$url"
  mkdir -p "$runner_dir"
  tar -xzf "$tmp_dir/$archive" -C "$runner_dir"
  rm -rf "$tmp_dir"
}

configure_runner() {
  local repo token
  if [[ -f "$runner_dir/.runner" ]]; then
    echo "Runner is already configured in $runner_dir; skipping registration."
    return
  fi
  repo="$(gh repo view --json nameWithOwner --jq .nameWithOwner)"
  token="$(gh api --method POST "repos/${repo}/actions/runners/registration-token" --jq .token)"
  (cd "$runner_dir" && ./config.sh \
    --url "https://github.com/${repo}" \
    --token "$token" \
    --name "$runner_name" \
    --labels "$runner_label" \
    --work _work \
    --unattended \
    --replace)
}

start_service() {
  if ! (cd "$runner_dir" && ./svc.sh status >/dev/null 2>&1); then
    (cd "$runner_dir" && ./svc.sh install)
  fi
  (cd "$runner_dir" && ./svc.sh start)
  (cd "$runner_dir" && ./svc.sh status)
}

main() {
  case "${1:-}" in
    --help | -h)
      usage
      return
      ;;
    "") ;;
    *) fail "Unknown argument: $1 (try --help)" ;;
  esac
  check_host
  install_runner
  configure_runner
  start_service
  echo "Done. Runner '$runner_name' (label: $runner_label) is installed in $runner_dir."
  echo "Future pushes to main will use it for the native tests while it is online."
}

main "$@"
