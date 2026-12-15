#!/usr/bin/env bash
# Offline speech packaging: pinned release data, flat library staging, archive
# unpacking, preservation of existing resources, and automatic cleanup.
set -euo pipefail

cd "$(dirname "$0")/.."
root=$PWD
# shellcheck source=scripts/package-offline-speech.sh
source ./scripts/package-offline-speech.sh

ok=0
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
pass() { ok=$((ok + 1)); }

check_platform() {
  local target=$1 asset=$2 size=$3 sha=$4
  shift 4
  offline_speech_platform "$target" || fail "no platform for $target"
  [[ "$speech_asset" == "sherpa-onnx-v1.13.8-${asset}.tar.bz2" ]] || fail "$target asset [$speech_asset]"
  [[ "$speech_archive_size" == "$size" ]] || fail "$target size [$speech_archive_size]"
  [[ "$speech_archive_sha256" == "$sha" ]] || fail "$target sha [$speech_archive_sha256]"
  [[ "$offline_speech_asset_url" == "https://github.com/k2-fsa/sherpa-onnx/releases/download/v1.13.8/$speech_asset" ]] ||
    fail "$target url [$offline_speech_asset_url]"
  local lib
  for lib in "$@"; do
    case " ${speech_libs[*]} " in
      *" $lib "*) ;;
      *) fail "$target libs [${speech_libs[*]}] missing $lib" ;;
    esac
  done
  [[ "${#speech_libs[@]}" -eq "$#" ]] || fail "$target libs [${speech_libs[*]}] count"
  pass
}

check_platform darwin-arm64 osx-arm64-shared-lib 8773198 \
  ae77050cdae565496059d96f5ab33d77b397a0864282a4e4a26e3b3b3effb948 \
  libsherpa-onnx-c-api.dylib libonnxruntime.dylib
check_platform darwin-amd64 osx-x64-shared-lib 10014197 \
  0f88371565a06372889c76266e253abd1b415fcc6f98232cabd968933efb0711 \
  libsherpa-onnx-c-api.dylib libonnxruntime.dylib
check_platform windows-amd64 win-x64-shared-MT-Release-lib 8032957 \
  b8eedf41bd6d3779218887b48367bb7a3ece5aaa7667f01f69ee823a12b0a9e7 \
  sherpa-onnx-c-api.dll onnxruntime.dll onnxruntime_providers_shared.dll

grep -q 'source ./scripts/package-offline-speech.sh' scripts/package-macos.sh ||
  fail "package-macos.sh does not source package-offline-speech.sh"
grep -q 'stage_offline_speech "darwin-\$arch"' scripts/package-macos.sh ||
  fail "package-macos.sh does not stage offline speech"
grep -q 'source ./scripts/package-offline-speech.sh' scripts/package-windows.sh ||
  fail "package-windows.sh does not source package-offline-speech.sh"
grep -q 'stage_offline_speech windows-amd64' scripts/package-windows.sh ||
  fail "package-windows.sh does not stage offline speech"
translation_line=$(grep -n 'stage_translation ' scripts/package-macos.sh | head -1 | cut -d: -f1)
speech_line=$(grep -n 'stage_offline_speech ' scripts/package-macos.sh | head -1 | cut -d: -f1)
[[ "$translation_line" -lt "$speech_line" ]] || fail "macOS speech staging must follow translation staging"
translation_line=$(grep -n 'stage_translation ' scripts/package-windows.sh | head -1 | cut -d: -f1)
speech_line=$(grep -n 'stage_offline_speech ' scripts/package-windows.sh | head -1 | cut -d: -f1)
[[ "$translation_line" -lt "$speech_line" ]] || fail "Windows speech staging must follow translation staging"
pass

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fixture() {
  local dir=$1 target=$2
  shift 2
  mkdir -p "$dir/$speech_unpack_dir/lib"
  local lib
  for lib in "$@"; do
    printf 'fixture %s\n' "$lib" > "$dir/$speech_unpack_dir/lib/$lib"
  done
}

offline_speech_platform darwin-arm64
fixture "$tmp/osx-arm" darwin-arm64 libsherpa-onnx-c-api.dylib libonnxruntime.dylib libsherpa-onnx-cxx-api.dylib
(cd "$tmp/osx-arm" && tar -cjf "$tmp/osx-arm.tar.bz2" "$speech_unpack_dir")
offline_speech_platform windows-amd64
fixture "$tmp/win" windows-amd64 sherpa-onnx-c-api.dll onnxruntime.dll onnxruntime_providers_shared.dll sherpa-onnx-cxx-api.dll onnxruntime.lib
(cd "$tmp/win" && tar -cjf "$tmp/win.tar.bz2" "$speech_unpack_dir")

# A wrong archive is rejected without touching the staged directory.
if verify_offline_speech_archive "$tmp/osx-arm.tar.bz2" >"$tmp/out" 2>"$tmp/err"; then
  fail "a mismatched archive passed verification"
fi
grep -q 'Size mismatch' "$tmp/err" || fail "size mismatch message missing: $(cat "$tmp/err")"
pass

repo="$tmp/repo"
mkdir -p "$repo/scripts" "$repo/resources/darwin-arm64/offline-translation" \
  "$repo/resources/darwin-arm64/offline-speech" "$repo/build"
cp scripts/package-offline-speech.sh scripts/package-translation.sh "$repo/scripts/"
printf 'translation\n' > "$repo/resources/darwin-arm64/offline-translation/keep.txt"
printf 'existing speech\n' > "$repo/resources/darwin-arm64/offline-speech/old.txt"
printf 'other\n' > "$repo/resources/darwin-arm64/other.txt"
printf 'icon\n' > "$repo/resources/icon.png"

# macOS: unpack into the flat directory, keep the other resources, and restore
# the existing development copy when the subshell exits.
(
  cd "$repo"
  source ./scripts/package-offline-speech.sh
  unpack_offline_speech_archive darwin-arm64 "$tmp/osx-arm.tar.bz2" "$repo/build/unpack-arm"
  prepare_offline_speech_resources darwin-arm64
  speech_stage_created=1
  copy_offline_speech_runtime "$speech_stage" darwin-arm64
  [[ -f resources/darwin-arm64/offline-speech/libsherpa-onnx-c-api.dylib ]] || exit 1
  [[ -f resources/darwin-arm64/offline-speech/libonnxruntime.dylib ]] || exit 1
  [[ ! -e resources/darwin-arm64/offline-speech/libsherpa-onnx-cxx-api.dylib ]] || exit 1
  [[ ! -e resources/darwin-arm64/offline-speech/old.txt ]] || exit 1
  [[ -f resources/darwin-arm64/offline-translation/keep.txt ]] || exit 1
  [[ -f resources/darwin-arm64/other.txt ]] || exit 1
)
[[ -f "$repo/resources/darwin-arm64/offline-speech/old.txt" ]] || fail "existing speech directory was not restored"
[[ ! -e "$repo/resources/darwin-arm64/offline-speech/libsherpa-onnx-c-api.dylib" ]] || fail "staged dylib remained"
[[ -f "$repo/resources/darwin-arm64/offline-translation/keep.txt" ]] || fail "translation resources changed"
[[ -f "$repo/resources/darwin-arm64/other.txt" ]] || fail "other platform resources changed"
[[ -f "$repo/resources/icon.png" ]] || fail "top-level resources changed"
pass

# Windows: same flat layout with the DLLs and its provider library, using the
# runtime override so the test needs no download. Failure before exit still
# removes the staged directory and the platform directory it created.
win_runtime="$tmp/win-runtime"
mkdir -p "$win_runtime"
for lib in sherpa-onnx-c-api.dll onnxruntime.dll onnxruntime_providers_shared.dll; do
  printf 'fixture %s\n' "$lib" > "$win_runtime/$lib"
done
set +e
(
  cd "$repo"
  source ./scripts/package-offline-speech.sh
  export EARLOOP_OFFLINE_SPEECH_RUNTIME="$win_runtime"
  stage_offline_speech windows-amd64
  [[ -f resources/windows-amd64/offline-speech/sherpa-onnx-c-api.dll ]] || exit 1
  [[ -f resources/windows-amd64/offline-speech/onnxruntime.dll ]] || exit 1
  [[ -f resources/windows-amd64/offline-speech/onnxruntime_providers_shared.dll ]] || exit 1
  [[ ! -e resources/windows-amd64/offline-speech/onnxruntime.lib ]] || exit 1
  false
)
status=$?
set -e
[[ "$status" -ne 0 ]] || fail "expected the failing subshell to stop"
[[ ! -e "$repo/resources/windows-amd64" ]] || fail "failed staging left resources/windows-amd64 behind"
for leftover in "$repo"/build/speech-dev.*; do
  [[ ! -e "$leftover" ]] || fail "speech backup directory remained: $leftover"
done
pass

# Staging a platform directory that already holds other resources removes only
# offline-speech on exit.
mkdir -p "$repo/resources/windows-amd64"
printf 'keep\n' > "$repo/resources/windows-amd64/keep.txt"
(
  cd "$repo"
  source ./scripts/package-offline-speech.sh
  export EARLOOP_OFFLINE_SPEECH_RUNTIME="$win_runtime"
  stage_offline_speech windows-amd64
  [[ -f resources/windows-amd64/offline-speech/onnxruntime.dll ]] || exit 1
)
[[ ! -e "$repo/resources/windows-amd64/offline-speech" ]] || fail "staged windows speech remained"
[[ -f "$repo/resources/windows-amd64/keep.txt" ]] || fail "existing windows resource was removed"
pass

# The packagers' exit cleanup restores both translation and speech resources.
mkdir -p "$repo/build/translation-dev.fixture"
mv "$repo/resources/darwin-arm64/offline-translation" "$repo/build/translation-dev.fixture/offline-translation"
(
  cd "$repo"
  source ./scripts/package-translation.sh
  source ./scripts/package-offline-speech.sh
  offline_stage="$repo/resources/darwin-arm64/offline-translation"
  offline_stage_created=1
  dev_backup="$repo/build/translation-dev.fixture"
  trap restore_translation_resources EXIT
  mkdir -p "$offline_stage"
  printf 'staged\n' > "$offline_stage/staged.txt"
  export EARLOOP_OFFLINE_SPEECH_RUNTIME="$win_runtime"
  stage_offline_speech windows-amd64
  restore_packaged_resources
  trap - EXIT
)
[[ -f "$repo/resources/darwin-arm64/offline-translation/keep.txt" ]] || fail "translation resource was not restored with speech"
[[ ! -e "$repo/resources/darwin-arm64/offline-translation/staged.txt" ]] || fail "staged translation resource remained"
[[ ! -e "$repo/resources/windows-amd64/offline-speech" ]] || fail "speech resource remained after combined cleanup"
pass

printf 'ok %s\n' "$ok"
