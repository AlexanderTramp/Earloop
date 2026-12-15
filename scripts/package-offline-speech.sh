#!/usr/bin/env bash
# Sourced by the desktop packagers from the project root.
#
# Stages the sherpa-onnx C API and ONNX Runtime shared libraries inside
# resources/<target>/offline-speech/ while the app is built. The libraries are
# kept flat in that directory so the app can load them in place, and macOS
# signing covers them as code among the app's resources. An existing
# development copy of the directory is backed up during the build and restored
# on exit, along with the offline-translation directory handled by
# package-translation.sh.

sherpa_release=v1.13.8
sherpa_release_base="https://github.com/k2-fsa/sherpa-onnx/releases/download/$sherpa_release"

speech_stage=""
speech_stage_created=""
speech_dev_backup=""
speech_platform_dir=""
speech_platform_created=""

offline_speech_platform() {
  local target=$1
  case "$target" in
    darwin-arm64)
      speech_release_platform=osx-arm64-shared-lib
      speech_archive_size=8773198
      speech_archive_sha256=ae77050cdae565496059d96f5ab33d77b397a0864282a4e4a26e3b3b3effb948
      speech_libs=(libsherpa-onnx-c-api.dylib libonnxruntime.dylib)
      ;;
    darwin-amd64)
      speech_release_platform=osx-x64-shared-lib
      speech_archive_size=10014197
      speech_archive_sha256=0f88371565a06372889c76266e253abd1b415fcc6f98232cabd968933efb0711
      speech_libs=(libsherpa-onnx-c-api.dylib libonnxruntime.dylib)
      ;;
    windows-amd64)
      speech_release_platform=win-x64-shared-MT-Release-lib
      speech_archive_size=8032957
      speech_archive_sha256=b8eedf41bd6d3779218887b48367bb7a3ece5aaa7667f01f69ee823a12b0a9e7
      speech_libs=(sherpa-onnx-c-api.dll onnxruntime.dll onnxruntime_providers_shared.dll)
      ;;
    *)
      echo "No bundled offline speech runtime for $target." >&2
      return 1
      ;;
  esac
  speech_asset="sherpa-onnx-${sherpa_release}-${speech_release_platform}.tar.bz2"
  speech_unpack_dir="sherpa-onnx-${sherpa_release}-${speech_release_platform}"
  offline_speech_asset_url="$sherpa_release_base/$speech_asset"
}

speech_file_size() {
  wc -c < "$1" | tr -d '[:space:]'
}

speech_file_sha256() {
  if command -v sha256sum >/dev/null; then
    sha256sum < "$1"
  else
    shasum -a 256 < "$1"
  fi
}

verify_offline_speech_archive() {
  local archive=$1 size actual
  size=$(speech_file_size "$archive")
  if [[ "$size" != "$speech_archive_size" ]]; then
    echo "Size mismatch for $archive: $size bytes, want $speech_archive_size. Remove the file and retry." >&2
    return 1
  fi
  actual=$(speech_file_sha256 "$archive")
  if [[ "${actual%% *}" != "$speech_archive_sha256" ]]; then
    echo "Checksum mismatch for $archive. Remove the file and retry." >&2
    return 1
  fi
}

verify_offline_speech_runtime() {
  local dir=$1 lib
  for lib in "${speech_libs[@]}"; do
    if [[ ! -f "$dir/$lib" || ! -s "$dir/$lib" ]]; then
      echo "Offline speech runtime is missing $lib in $dir." >&2
      return 1
    fi
  done
}

# Unpacks a verified release archive and points offline_speech_runtime at its
# lib directory. Only the libraries this app uses are copied from there.
unpack_offline_speech_archive() {
  local target=$1 archive=$2 dest=$3
  offline_speech_platform "$target" || return 1
  rm -rf -- "$dest"
  mkdir -p "$dest"
  tar -xjf "$archive" -C "$dest"
  local libdir="$dest/$speech_unpack_dir/lib"
  verify_offline_speech_runtime "$libdir" || return 1
  offline_speech_runtime=$libdir
}

fetch_offline_speech_runtime() {
  local target=$1
  offline_speech_platform "$target" || return 1
  local override=${EARLOOP_OFFLINE_SPEECH_RUNTIME:-}
  if [[ -n "$override" ]]; then
    verify_offline_speech_runtime "$override" || return 1
    offline_speech_runtime=$override
    return 0
  fi
  local cache="$PWD/build/speech-assets"
  local archive="$cache/$speech_asset"
  mkdir -p "$cache"
  if [[ ! -s "$archive" ]]; then
    curl --fail --location --retry 3 --connect-timeout 20 --output "$archive.part" "$offline_speech_asset_url"
    mv -f -- "$archive.part" "$archive"
  fi
  verify_offline_speech_archive "$archive" || return 1
  unpack_offline_speech_archive "$target" "$archive" "$cache/$target"
}

restore_offline_speech_resources() {
  local stage=${speech_stage:-} created=${speech_stage_created:-}
  local backup=${speech_dev_backup:-} platform=${speech_platform_dir:-}
  local platform_created=${speech_platform_created:-}
  speech_stage=""
  speech_stage_created=""
  speech_dev_backup=""
  speech_platform_dir=""
  speech_platform_created=""
  if [[ -n "$created" && -n "$stage" ]]; then
    rm -rf -- "$stage"
  fi
  if [[ -n "$backup" ]]; then
    if [[ -e "$backup/offline-speech" || -L "$backup/offline-speech" ]]; then
      mv -- "$backup/offline-speech" "$stage"
    fi
    rmdir -- "$backup" 2>/dev/null || rm -rf -- "$backup"
  fi
  if [[ -n "$platform_created" && -n "$platform" ]]; then
    rmdir -- "$platform" 2>/dev/null || true
  fi
}

restore_packaged_resources() {
  if declare -F restore_translation_resources >/dev/null 2>&1; then
    if [[ -n "${offline_stage:-}" || -n "${dev_backup:-}" || -n "${offline_stage_created:-}" ]]; then
      restore_translation_resources
    fi
  fi
  restore_offline_speech_resources
}

prepare_offline_speech_resources() {
  local target=$1 resource_root platform_dir
  resource_root=$(cd resources && pwd -P)
  platform_dir="$resource_root/$target"
  trap restore_packaged_resources EXIT
  speech_platform_created=""
  if [[ ! -d "$platform_dir" ]]; then
    mkdir -p "$platform_dir"
    speech_platform_created=1
  fi
  if [[ "$(cd "$platform_dir" && pwd -P)" != "$platform_dir" ]]; then
    echo "The platform resource directory must be inside $resource_root." >&2
    return 1
  fi
  speech_platform_dir="$platform_dir"
  speech_stage="$platform_dir/offline-speech"
  speech_stage_created=""
  speech_dev_backup=""
  if [[ -e "$speech_stage" || -L "$speech_stage" ]]; then
    mkdir -p build
    local backup
    backup=$(mktemp -d "$PWD/build/speech-dev.XXXXXX")
    mv -- "$speech_stage" "$backup/offline-speech"
    speech_dev_backup=$backup
  fi
}

copy_offline_speech_runtime() {
  local stage=$1 target=$2
  offline_speech_platform "$target" || return 1
  verify_offline_speech_runtime "$offline_speech_runtime" || return 1
  mkdir "$stage"
  local lib
  for lib in "${speech_libs[@]}"; do
    cp -p -- "$offline_speech_runtime/$lib" "$stage/$lib"
  done
}

# Fetches, verifies, unpacks and stages the runtime for target. The caller's
# exit trap restores both this directory and the translation directory.
stage_offline_speech() {
  local target=$1
  fetch_offline_speech_runtime "$target"
  prepare_offline_speech_resources "$target"
  speech_stage_created=1
  trap restore_packaged_resources EXIT
  copy_offline_speech_runtime "$speech_stage" "$target"
}
