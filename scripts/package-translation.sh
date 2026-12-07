#!/usr/bin/env bash
# Sourced by the desktop packagers from the project root.
fetch_translation_asset() {
  local url=$1 output=$2 checksum=${3:-}
  if [[ ! -s "$output" ]]; then
    curl --fail --location --retry 3 --connect-timeout 20 --output "$output.part" "$url"
    mv -f -- "$output.part" "$output"
  fi
  if [[ -n "$checksum" ]]; then
    local actual
    if command -v sha256sum >/dev/null; then
      actual=$(sha256sum < "$output")
    else
      actual=$(shasum -a 256 < "$output")
    fi
    if [[ "${actual%% *}" != "$checksum" ]]; then
      echo "Checksum mismatch for $output. Remove the file and retry." >&2
      return 1
    fi
  fi
}

restore_translation_resources() {
  if [[ -n "$offline_stage_created" ]]; then
    rm -rf -- "$offline_stage"
  fi
  if [[ -n "$dev_backup" ]]; then
    mv -- "$dev_backup/offline-translation" "$offline_stage"
    rmdir -- "$dev_backup"
  fi
}

prepare_translation_resources() {
  local target=$1 resource_root platform_dir
  resource_root=$(cd resources && pwd -P)
  platform_dir="$resource_root/$target"
  mkdir -p "$platform_dir"
  if [[ "$(cd "$platform_dir" && pwd -P)" != "$platform_dir" ]]; then
    echo "The platform resource directory must be inside $resource_root." >&2
    return 1
  fi
  offline_stage="$platform_dir/offline-translation"
  offline_stage_created=""
  dev_backup=""
  trap restore_translation_resources EXIT
  if [[ -e "$offline_stage" || -L "$offline_stage" ]]; then
    mkdir -p build
    local backup
    backup=$(mktemp -d "$PWD/build/translation-dev.XXXXXX")
    mv -- "$offline_stage" "$backup/offline-translation"
    dev_backup=$backup
  fi
}

# Downloads, verifies and unpacks the model license and the inference runtime for
# target into build/translation-assets, and sets translation_license and
# translation_runtime to where they are. EARLOOP_TRANSLATION_LICENSE and
# EARLOOP_TRANSLATION_RUNTIME override the downloads.
fetch_translation_runtime() {
  local target=$1 server=$2
  local license=${EARLOOP_TRANSLATION_LICENSE:-}
  local runtime=${EARLOOP_TRANSLATION_RUNTIME:-}
  local cache="$PWD/build/translation-assets"
  local model_base="https://huggingface.co/tencent/Hy-MT2-1.8B-GGUF/resolve/main"
  local runtime_base="https://github.com/ggml-org/llama.cpp/releases/download/b12774"
  mkdir -p "$cache"
  if [[ -z "$license" ]]; then
    license="$cache/HY-MT2-LICENSE.txt"
    fetch_translation_asset "$model_base/LICENSE.txt" "$license"
  fi
  if [[ -z "$runtime" ]]; then
    local asset checksum
    case "$target" in
      darwin-arm64)
        asset=llama-b12774-bin-macos-arm64.tar.gz
        checksum=70311c4751ed3221e63f47769327dd088d7400f76dcfb81c66ec843db165814d ;;
      darwin-amd64)
        asset=llama-b12774-bin-macos-x64.tar.gz
        checksum=0368e3dbdae70065a928c130aa235efc84090bb7817c3267998f00df4e6ed862 ;;
      windows-amd64)
        asset=llama-b12774-bin-win-cpu-x64.zip
        checksum=44b70b20f3374eec3d16a002beceefef33cc3565678caeb3eea5f6cacba61836 ;;
      *) echo "No bundled runtime for $target." >&2; return 1 ;;
    esac
    fetch_translation_asset "$runtime_base/$asset" "$cache/$asset" "$checksum"
    local unpacked="$cache/$target"
    mkdir -p "$unpacked"
    case "$asset" in
      *.zip) unzip -oq "$cache/$asset" -d "$unpacked" ;;
      *) tar -xzf "$cache/$asset" -C "$unpacked" ;;
    esac
    local executable
    executable=$(find "$unpacked" -type f -name "$server" -print -quit)
    if [[ -z "$executable" ]]; then
      echo "Could not find $server in $asset." >&2
      return 1
    fi
    runtime=$(dirname "$executable")
  fi
  if [[ ! -s "$license" || ! -s "$runtime/$server" ]]; then
    echo "Packaging requires the model license and $server with its runtime libraries and notices." >&2
    return 1
  fi
  translation_license=$license
  translation_runtime=$runtime
}

# Copies the license and the runtime into a fresh directory at stage.
copy_translation_runtime() {
  local stage=$1 server=$2
  mkdir "$stage"
  mkdir "$stage/runtime"
  cp -R "$translation_runtime/." "$stage/runtime/"
  cp "$translation_license" "$stage/MODEL-LICENSE.txt"
  chmod +x "$stage/runtime/$server"
}

# The offline translation model (about 1.1 GB) is not packaged: the app downloads
# it once on first launch. The installer carries the inference runtime and the
# model's license, which are small.
stage_translation() {
  local target=$1 server=$2
  fetch_translation_runtime "$target" "$server"
  prepare_translation_resources "$target"
  offline_stage_created=1
  copy_translation_runtime "$offline_stage" "$server"
}
