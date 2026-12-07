#!/usr/bin/env bash
# Sourced by the package scripts. MyGo signs each platform's build when
# MYGO_UPDATER_PRIVATE_KEY is set, and writes the update archive, delta updates
# and manifest next to the app; this moves them into build/, where the release
# picks them up. Installed apps update from these files.

collect_update_files() {
  local platform_dir=$1 file found=0
  for file in "$platform_dir"/earloop-*.tar.gz "$platform_dir"/earloop-*.delta "$platform_dir"/update-*.json; do
    [[ -f "$file" ]] || continue
    mv -- "$file" build/
    found=1
  done
  if [[ -n "${MYGO_UPDATER_PRIVATE_KEY:-}" && $found == 0 ]]; then
    echo "MYGO_UPDATER_PRIVATE_KEY is set but no update files were written to $platform_dir." >&2
    return 1
  fi
}
