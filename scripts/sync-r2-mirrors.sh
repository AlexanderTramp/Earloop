#!/usr/bin/env bash
set -euo pipefail

# Sync pinned model and tool mirrors from upstream sources into Cloudflare R2.
# Reads the single-source-of-truth manifest from `go run ./cmd/r2mirror`.

scope="${SYNC_SCOPE:-all}"
key_filter="${SYNC_KEY:-}"
force="${SYNC_FORCE:-false}"
dry_run="false"

usage() {
  cat <<'USAGE'
Usage: scripts/sync-r2-mirrors.sh [options]

Options:
  --scope <all|models|tools>  Limit entries by category (default: all)
  --key <key[,key...]>        Limit to specific R2 object key(s)
  --force                     Re-upload even when R2 already has an object of the same size
  --dry-run                   Print planned operations without contacting R2 or downloading
  -h, --help                  Show this help

Environment variables:
  R2_ACCESS_KEY_ID (or AWS_ACCESS_KEY_ID)
  R2_SECRET_ACCESS_KEY (or AWS_SECRET_ACCESS_KEY)
  R2_ENDPOINT
  R2_BUCKET
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --scope)
      scope="${2:?missing value for --scope}"
      shift 2
      ;;
    --key)
      key_filter="${2:?missing value for --key}"
      shift 2
      ;;
    --force)
      force="true"
      shift
      ;;
    --dry-run)
      dry_run="true"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown argument: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

case "$scope" in
  all|models|tools) ;;
  *)
    echo "Invalid --scope '$scope' (want all, models, or tools)" >&2
    exit 1
    ;;
esac

case "$force" in
  true|TRUE|1|yes) force="true" ;;
  false|FALSE|0|no|"") force="false" ;;
  *)
    echo "Invalid force flag '$force' (want true or false)" >&2
    exit 1
    ;;
esac

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/.." && pwd)"
cd "$repo_root"

export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-${R2_ACCESS_KEY_ID:-}}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-${R2_SECRET_ACCESS_KEY:-}}"
export AWS_DEFAULT_REGION="${AWS_DEFAULT_REGION:-auto}"
R2_ENDPOINT="${R2_ENDPOINT:-}"
R2_BUCKET="${R2_BUCKET:-}"

if [[ "$dry_run" != "true" ]]; then
  for var in AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY R2_ENDPOINT R2_BUCKET; do
    if [[ -z "${!var}" ]]; then
      echo "Missing required environment variable: $var" >&2
      exit 1
    fi
  done
  for cmd in go python3 curl aws; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
      echo "Missing required command: $cmd" >&2
      exit 1
    fi
  done
else
  for cmd in go python3; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
      echo "Missing required command: $cmd" >&2
      exit 1
    fi
  done
fi

sha256_file() {
  local file="$1"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$file" | awk '{print $1}'
  else
    shasum -a 256 "$file" | awk '{print $1}'
  fi
}

workdir="$(mktemp -d "${TMPDIR:-/tmp}/earloop-r2-sync.XXXXXX")"
trap 'rm -rf "$workdir"' EXIT

manifest="$workdir/manifest.json"
go run ./cmd/r2mirror -scope "$scope" -key "$key_filter" > "$manifest"

count="$(python3 -c 'import json,sys; print(len(json.load(open(sys.argv[1]))))' "$manifest")"
if [[ "$count" -eq 0 ]]; then
  echo "No matching R2 mirror entries (scope=$scope key=${key_filter:-*})." >&2
  exit 1
fi

echo "Found $count mirror entry/entries (scope=$scope, force=$force, dry_run=$dry_run)."

entries_tsv="$workdir/entries.tsv"
python3 - "$manifest" > "$entries_tsv" <<'PY'
import json, sys
for item in json.load(open(sys.argv[1], encoding="utf-8")):
    sources = "|".join(item["sources"])
    print("\t".join([
        item["key"],
        item["sha256"],
        str(item["size"]),
        item["contentType"],
        sources,
    ]))
PY

synced=0
skipped=0
failed=0
payload="$workdir/payload"
head_err="$workdir/head.err"

while IFS=$'\t' read -r key expected_sha expected_size content_type sources_joined; do
  if [[ "$dry_run" == "true" ]]; then
    echo "[dry-run] $key (size=$expected_size sha256=${expected_sha:0:12}... type=$content_type)"
    continue
  fi

  if [[ "$force" != "true" ]]; then
    if remote_size="$(aws s3api head-object \
      --bucket "$R2_BUCKET" \
      --key "$key" \
      --endpoint-url "$R2_ENDPOINT" \
      --query ContentLength \
      --output text 2>"$head_err")"; then
      if [[ "$remote_size" == "$expected_size" ]]; then
        echo "[skip] $key (already present with size $remote_size)"
        skipped=$((skipped + 1))
        continue
      fi
      echo "[update] $key (remote size $remote_size != expected $expected_size)"
    else
      if grep -qiE '(404|Not Found|NoSuchKey)' "$head_err"; then
        echo "[new] $key"
      else
        echo "[error] head-object failed for $key:" >&2
        cat "$head_err" >&2
        failed=$((failed + 1))
        continue
      fi
    fi
  else
    echo "[force] $key"
  fi

  IFS='|' read -r -a sources <<< "$sources_joined"
  downloaded="false"
  for url in "${sources[@]}"; do
    rm -f "$payload"
    echo "  -> downloading $url"
    if ! curl --fail --location --silent --show-error \
      --retry 3 --retry-delay 2 \
      --connect-timeout 20 --max-time 1800 \
      --user-agent "Earloop-R2-Mirror/1.0" \
      --output "$payload" \
      "$url"; then
      echo "  !! download failed: $url" >&2
      rm -f "$payload"
      continue
    fi
    got_sha="$(sha256_file "$payload")"
    if [[ "$got_sha" != "$expected_sha" ]]; then
      echo "  !! sha256 mismatch for $url: got $got_sha, want $expected_sha" >&2
      rm -f "$payload"
      continue
    fi
    downloaded="true"
    break
  done

  if [[ "$downloaded" != "true" ]]; then
    echo "[fail] $key: all upstream sources failed or did not match sha256" >&2
    rm -f "$payload"
    failed=$((failed + 1))
    continue
  fi

  got_size="$(wc -c < "$payload" | tr -d '[:space:]')"
  if [[ "$got_size" != "$expected_size" ]]; then
    echo "[fail] $key: size mismatch after sha256 verify (got $got_size, want $expected_size)" >&2
    rm -f "$payload"
    failed=$((failed + 1))
    continue
  fi

  echo "  -> uploading s3://${R2_BUCKET}/${key} ($content_type)"
  if aws s3 cp "$payload" "s3://${R2_BUCKET}/${key}" \
    --endpoint-url "$R2_ENDPOINT" \
    --content-type "$content_type" \
    --cache-control "public, max-age=31536000, immutable" \
    --no-progress; then
    echo "[ok] $key"
    synced=$((synced + 1))
  else
    echo "[fail] $key: upload failed" >&2
    failed=$((failed + 1))
  fi

  # Remove immediately to keep GitHub Actions runner disk usage bounded.
  rm -f "$payload"
done < "$entries_tsv"

if [[ "$dry_run" == "true" ]]; then
  echo "Dry run complete ($count entry/entries)."
  exit 0
fi

echo "Summary: synced=$synced skipped=$skipped failed=$failed"
if [[ "$failed" -gt 0 ]]; then
  exit 1
fi
