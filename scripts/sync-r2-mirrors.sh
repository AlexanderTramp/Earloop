#!/usr/bin/env bash
set -euo pipefail

# Sync pinned model, tool, yt-dlp latest, and NCE course mirrors from upstream
# sources into Cloudflare R2. Reads manifests from `go run ./cmd/r2mirror`.

scope="${SYNC_SCOPE:-all}"
key_filter="${SYNC_KEY:-}"
force="${SYNC_FORCE:-false}"
dry_run="false"

usage() {
  cat <<'USAGE'
Usage: scripts/sync-r2-mirrors.sh [options]

Options:
  --scope <all|models|tools|nce|voa-lle|yt-dlp>  Limit entries by category (default: all)
  --key <key[,key...]>                   Limit to specific R2 object key(s)
  --force                                Re-upload even when R2 already has an object
  --dry-run                              Print planned operations without contacting R2 or downloading
  -h, --help                             Show this help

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
  all|models|tools|nce|voa-lle|yt-dlp) ;;
  *)
    echo "Invalid --scope '$scope' (want all, models, tools, nce, voa-lle, or yt-dlp)" >&2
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
  for cmd in go python3 curl aws tar; do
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

total_synced=0
total_skipped=0
total_failed=0

sync_pinned() {
  local target_scope="$1"
  local manifest="$workdir/manifest-${target_scope}.json"
  go run ./cmd/r2mirror -scope "$target_scope" -key "$key_filter" > "$manifest"

  local count
  count="$(python3 -c 'import json,sys; print(len(json.load(open(sys.argv[1]))))' "$manifest")"
  if [[ "$count" -eq 0 ]]; then
    if [[ -n "$key_filter" ]]; then
      echo "No matching pinned entries (scope=$target_scope key=$key_filter)."
      return 0
    fi
    echo "No matching R2 mirror entries (scope=$target_scope)." >&2
    return 1
  fi

  echo "Found $count pinned mirror entry/entries (scope=$target_scope, force=$force, dry_run=$dry_run)."

  local entries_tsv="$workdir/entries-${target_scope}.tsv"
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

  local synced=0 skipped=0 failed=0
  local payload="$workdir/payload"
  local head_err="$workdir/head.err"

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
    local downloaded="false"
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
      local got_sha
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

    local got_size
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

    rm -f "$payload"
  done < "$entries_tsv"

  total_synced=$((total_synced + synced))
  total_skipped=$((total_skipped + skipped))
  total_failed=$((total_failed + failed))
}

sync_yt_dlp() {
  if [[ -n "$key_filter" && "$key_filter" != *"yt-dlp"* ]]; then
    return 0
  fi
  local base="https://github.com/yt-dlp/yt-dlp/releases/latest/download"
  local r2_prefix="tools/yt-dlp/latest"
  local cache_control="public, max-age=300"

  if [[ "$dry_run" == "true" ]]; then
    echo "[dry-run] $r2_prefix/yt-dlp_macos.zip (cache=$cache_control)"
    echo "[dry-run] $r2_prefix/yt-dlp.exe (cache=$cache_control)"
    echo "[dry-run] $r2_prefix/SHA2-256SUMS (uploaded last, cache=$cache_control)"
    return 0
  fi

  local sums_upstream="$workdir/yt-dlp-SHA2-256SUMS"
  local sums_remote="$workdir/yt-dlp-SHA2-256SUMS.remote"
  local downloaded="false"
  for url in "$base/SHA2-256SUMS" "https://gh-proxy.com/$base/SHA2-256SUMS" "https://ghproxy.net/$base/SHA2-256SUMS"; do
    echo "  -> downloading $url"
    if curl --fail --location --silent --show-error \
      --retry 3 --retry-delay 2 \
      --connect-timeout 20 --max-time 60 \
      --user-agent "Earloop-R2-Mirror/1.0" \
      --output "$sums_upstream" "$url"; then
      downloaded="true"
      break
    fi
    rm -f "$sums_upstream"
  done
  if [[ "$downloaded" != "true" ]]; then
    echo "[fail] yt-dlp: failed to download SHA2-256SUMS" >&2
    total_failed=$((total_failed + 1))
    return 0
  fi

  if [[ "$force" != "true" ]]; then
    if aws s3 cp "s3://${R2_BUCKET}/${r2_prefix}/SHA2-256SUMS" "$sums_remote" \
      --endpoint-url "$R2_ENDPOINT" --no-progress >/dev/null 2>&1; then
      if cmp -s "$sums_upstream" "$sums_remote"; then
        echo "[skip] yt-dlp latest (SHA2-256SUMS unchanged)"
        total_skipped=$((total_skipped + 3))
        return 0
      fi
    fi
  fi

  local files=("yt-dlp_macos.zip:application/zip" "yt-dlp.exe:application/octet-stream")
  local staged=()
  for spec in "${files[@]}"; do
    local name="${spec%%:*}"
    local ctype="${spec#*:}"
    local want_sha
    want_sha="$(awk -v f="$name" '$2 == f {print $1; exit}' "$sums_upstream")"
    if [[ -z "$want_sha" ]]; then
      echo "[fail] yt-dlp: $name missing from SHA2-256SUMS" >&2
      total_failed=$((total_failed + 1))
      return 0
    fi
    local dest="$workdir/$name"
    local ok="false"
    for url in "$base/$name" "https://gh-proxy.com/$base/$name" "https://ghproxy.net/$base/$name"; do
      rm -f "$dest"
      echo "  -> downloading $url"
      if ! curl --fail --location --silent --show-error \
        --retry 3 --retry-delay 2 \
        --connect-timeout 20 --max-time 600 \
        --user-agent "Earloop-R2-Mirror/1.0" \
        --output "$dest" "$url"; then
        continue
      fi
      local got_sha
      got_sha="$(sha256_file "$dest")"
      if [[ "$got_sha" == "$want_sha" ]]; then
        ok="true"
        break
      fi
      echo "  !! sha256 mismatch for $url: got $got_sha, want $want_sha" >&2
      rm -f "$dest"
    done
    if [[ "$ok" != "true" ]]; then
      echo "[fail] yt-dlp: failed to download or verify $name" >&2
      total_failed=$((total_failed + 1))
      return 0
    fi
    staged+=("$name:$ctype")
  done

  # Upload binaries first, then SHA2-256SUMS last so clients never see a new
  # checksum pointing at an older binary.
  for spec in "${staged[@]}"; do
    local name="${spec%%:*}"
    local ctype="${spec#*:}"
    echo "  -> uploading s3://${R2_BUCKET}/${r2_prefix}/${name} ($ctype)"
    if aws s3 cp "$workdir/$name" "s3://${R2_BUCKET}/${r2_prefix}/${name}" \
      --endpoint-url "$R2_ENDPOINT" \
      --content-type "$ctype" \
      --cache-control "$cache_control" \
      --no-progress; then
      echo "[ok] ${r2_prefix}/${name}"
      total_synced=$((total_synced + 1))
    else
      echo "[fail] ${r2_prefix}/${name}: upload failed" >&2
      total_failed=$((total_failed + 1))
      return 0
    fi
    rm -f "$workdir/$name"
  done

  echo "  -> uploading s3://${R2_BUCKET}/${r2_prefix}/SHA2-256SUMS (text/plain; charset=utf-8)"
  if aws s3 cp "$sums_upstream" "s3://${R2_BUCKET}/${r2_prefix}/SHA2-256SUMS" \
    --endpoint-url "$R2_ENDPOINT" \
    --content-type "text/plain; charset=utf-8" \
    --cache-control "$cache_control" \
    --no-progress; then
    echo "[ok] ${r2_prefix}/SHA2-256SUMS"
    total_synced=$((total_synced + 1))
  else
    echo "[fail] ${r2_prefix}/SHA2-256SUMS: upload failed" >&2
    total_failed=$((total_failed + 1))
  fi
}

sync_nce() {
  local manifest="$workdir/nce-manifest.json"
  go run ./cmd/r2mirror -scope nce -key "$key_filter" > "$manifest"

  local audio_count image_count
  audio_count="$(python3 -c 'import json,sys; print(len(json.load(open(sys.argv[1]))["audio"]))' "$manifest")"
  image_count="$(python3 -c 'import json,sys; print(len(json.load(open(sys.argv[1]))["images"]))' "$manifest")"
  echo "Found NCE manifest: audio=$audio_count image=$image_count (force=$force, dry_run=$dry_run)."

  if [[ "$dry_run" == "true" ]]; then
    python3 - "$manifest" <<'PY'
import json, sys
m = json.load(open(sys.argv[1], encoding="utf-8"))
print(f"[dry-run] visual-nce commit={m['visualCommit']} archive={m['archiveURLs'][0]}")
for item in m["audio"][:3]:
    print(f"[dry-run] {item['key']} ({item['contentType']}) <- {item['sources'][0]}")
if len(m["audio"]) > 3:
    print(f"[dry-run] ... ({len(m['audio']) - 3} more audio/lrc/cover objects)")
for item in m["images"][:3]:
    print(f"[dry-run] {item['key']} ({item['contentType']}) <- archive:{item['archivePath']}")
if len(m["images"]) > 3:
    print(f"[dry-run] ... ({len(m['images']) - 3} more image objects)")
PY
    return 0
  fi

  local existing_json="$workdir/nce-existing.json"
  if [[ "$force" != "true" ]]; then
    echo "Listing existing R2 objects under nce/..."
    aws s3api list-objects-v2 \
      --bucket "$R2_BUCKET" \
      --prefix "nce/" \
      --endpoint-url "$R2_ENDPOINT" \
      --output json > "$existing_json"
  else
    echo '{}' > "$existing_json"
  fi

  local stats_file="$workdir/nce-stats.json"
  python3 - "$manifest" "$existing_json" "$workdir" "$R2_BUCKET" "$R2_ENDPOINT" "$force" "$stats_file" <<'PY'
import concurrent.futures
import json
import os
import shutil
import subprocess
import sys
import tempfile

manifest_path, existing_path, workdir, bucket, endpoint, force_str, stats_path = sys.argv[1:8]
force = force_str == "true"

manifest = json.load(open(manifest_path, encoding="utf-8"))
existing_raw = json.load(open(existing_path, encoding="utf-8"))
existing = {}
for obj in existing_raw.get("Contents") or []:
    size = int(obj.get("Size") or 0)
    if size > 0:
        existing[obj["Key"]] = size

cache_control = "public, max-age=31536000, immutable"
synced = 0
skipped = 0
failed = 0

def upload_file(local_path, key, content_type):
    cmd = [
        "aws", "s3", "cp", local_path, f"s3://{bucket}/{key}",
        "--endpoint-url", endpoint,
        "--content-type", content_type,
        "--cache-control", cache_control,
        "--no-progress",
    ]
    res = subprocess.run(cmd, capture_output=True, text=True)
    if res.returncode != 0:
        raise RuntimeError(res.stderr.strip() or f"aws s3 cp exited {res.returncode}")

def sync_audio_item(item):
    key = item["key"]
    if not force and key in existing:
        return "skip", key, ""
    fd, tmp_path = tempfile.mkstemp(dir=workdir, prefix="nce-audio-")
    os.close(fd)
    try:
        last_err = ""
        ok = False
        for src in item["sources"]:
            cmd = [
                "curl", "--fail", "--location", "--silent", "--show-error",
                "--retry", "3", "--retry-delay", "2",
                "--connect-timeout", "20", "--max-time", "300",
                "--user-agent", "Earloop-R2-Mirror/1.0",
                "--output", tmp_path, src,
            ]
            res = subprocess.run(cmd, capture_output=True, text=True)
            if res.returncode == 0 and os.path.getsize(tmp_path) > 0:
                ok = True
                break
            last_err = res.stderr.strip() or f"curl exited {res.returncode}"
        if not ok:
            return "fail", key, last_err
        upload_file(tmp_path, key, item["contentType"])
        return "ok", key, ""
    except Exception as exc:
        return "fail", key, str(exc)
    finally:
        if os.path.exists(tmp_path):
            os.remove(tmp_path)

audio_items = manifest.get("audio") or []
if audio_items:
    print(f"Syncing {len(audio_items)} NCE audio/LRC/cover files (8 workers)...")
    with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
        for i, (status, key, err) in enumerate(pool.map(sync_audio_item, audio_items), 1):
            if status == "ok":
                synced += 1
            elif status == "skip":
                skipped += 1
            else:
                failed += 1
                print(f"[fail] {key}: {err}", file=sys.stderr)
            if i % 50 == 0 or i == len(audio_items):
                print(f"  audio progress: {i}/{len(audio_items)} (synced={synced} skipped={skipped} failed={failed})")

image_items = [it for it in (manifest.get("images") or []) if force or it["key"] not in existing]
skipped += len(manifest.get("images") or []) - len(image_items)

if image_items:
    archive_path = os.path.join(workdir, "visual-nce.tar.gz")
    extract_dir = os.path.join(workdir, "visual-nce-extract")
    os.makedirs(extract_dir, exist_ok=True)
    try:
        downloaded = False
        for url in manifest["archiveURLs"]:
            print(f"Downloading visual-nce archive: {url}")
            cmd = [
                "curl", "--fail", "--location", "--silent", "--show-error",
                "--retry", "3", "--retry-delay", "2",
                "--connect-timeout", "20", "--max-time", "600",
                "--user-agent", "Earloop-R2-Mirror/1.0",
                "--output", archive_path, url,
            ]
            res = subprocess.run(cmd, capture_output=True, text=True)
            if res.returncode == 0 and os.path.getsize(archive_path) > 0:
                downloaded = True
                break
            print(f"  !! archive download failed: {res.stderr.strip()}", file=sys.stderr)
        if not downloaded:
            print("[fail] visual-nce: all archive URLs failed", file=sys.stderr)
            failed += len(image_items)
        else:
            subprocess.run(["tar", "-xzf", archive_path, "-C", extract_dir], check=True)
            roots = [os.path.join(extract_dir, d) for d in os.listdir(extract_dir) if os.path.isdir(os.path.join(extract_dir, d))]
            if not roots:
                raise RuntimeError("visual-nce archive extracted no directory")
            root_dir = roots[0]

            def sync_image_item(item):
                key = item["key"]
                local_path = os.path.join(root_dir, item["archivePath"])
                if not os.path.isfile(local_path) or os.path.getsize(local_path) == 0:
                    return "fail", key, f"missing in archive: {item['archivePath']}"
                try:
                    upload_file(local_path, key, item["contentType"])
                    return "ok", key, ""
                except Exception as exc:
                    return "fail", key, str(exc)

            print(f"Uploading {len(image_items)} visual-nce images (8 workers)...")
            img_synced = img_failed = 0
            with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
                for i, (status, key, err) in enumerate(pool.map(sync_image_item, image_items), 1):
                    if status == "ok":
                        synced += 1
                        img_synced += 1
                    else:
                        failed += 1
                        img_failed += 1
                        print(f"[fail] {key}: {err}", file=sys.stderr)
                    if i % 100 == 0 or i == len(image_items):
                        print(f"  image progress: {i}/{len(image_items)} (synced={img_synced} failed={img_failed})")
    finally:
        if os.path.exists(archive_path):
            os.remove(archive_path)
        shutil.rmtree(extract_dir, ignore_errors=True)
else:
    print(f"All {len(manifest.get('images') or [])} visual-nce images already exist on R2.")

with open(stats_path, "w", encoding="utf-8") as fh:
    json.dump({"synced": synced, "skipped": skipped, "failed": failed}, fh)
PY

  local s k f
  read -r s k f < <(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); print(d["synced"], d["skipped"], d["failed"])' "$stats_file")
  total_synced=$((total_synced + s))
  total_skipped=$((total_skipped + k))
  total_failed=$((total_failed + f))
}

sync_voa_lle() {
  local manifest="$workdir/manifest-voa-lle.json"
  go run ./cmd/r2mirror -scope voa-lle -key "$key_filter" > "$manifest"

  local lesson_count
  lesson_count="$(python3 -c 'import json,sys; print(len(json.load(open(sys.argv[1]))))' "$manifest")"
  echo "VOA Let's Learn English mirror manifest: $lesson_count lessons (force=$force, dry_run=$dry_run)."
  if [[ "$lesson_count" -eq 0 ]]; then
    return 0
  fi
  if [[ "$dry_run" == "true" ]]; then
    python3 - "$manifest" <<'PY'
import json, sys
for l in json.load(open(sys.argv[1], encoding="utf-8")):
    print(f"[dry-run] {l['videoKey']} + {l['subtitleKey']} + {l['thumbKey']} <- {l['pageUrl']}")
PY
    return 0
  fi

  local ytdlp_bin="${YT_DLP_BIN:-yt-dlp}"
  if ! command -v "$ytdlp_bin" >/dev/null 2>&1; then
    ytdlp_bin=""
  fi

  local cookies_file=""
  if [[ -n "${YT_DLP_COOKIES_B64:-}" ]]; then
    cookies_file="$workdir/yt-cookies.txt"
    python3 -c 'import base64,os,sys; open(sys.argv[1],"wb").write(base64.b64decode(os.environ["YT_DLP_COOKIES_B64"]))' "$cookies_file"
  fi

  local existing_file="$workdir/r2-voa-lle-existing.txt"
  echo "Listing existing R2 objects under voa-lle/..."
  aws s3api list-objects-v2 \
    --bucket "$R2_BUCKET" \
    --prefix "voa-lle/" \
    --endpoint-url "$R2_ENDPOINT" \
    --query 'Contents[].Key' \
    --output text > "$existing_file" 2>/dev/null || true

  local stats_file="$workdir/voa-lle-stats.json"
  python3 - "$manifest" "$existing_file" "$workdir" "$R2_BUCKET" "$R2_ENDPOINT" "$force" "$ytdlp_bin" "$cookies_file" "$stats_file" <<'PY'
import concurrent.futures
import glob
import html as html_lib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import threading
import time
import urllib.parse

manifest_path, existing_path, workdir, bucket, endpoint, force_str, ytdlp_bin, cookies_file, stats_path = sys.argv[1:10]
force = force_str == "true"
cookies_browser = os.environ.get("YT_DLP_COOKIES_FROM_BROWSER", "").strip()
yt_cookie_args = []
if cookies_file:
    yt_cookie_args = ["--cookies", cookies_file]
elif cookies_browser:
    yt_cookie_args = ["--cookies-from-browser", cookies_browser]

lessons = json.load(open(manifest_path, encoding="utf-8"))
existing = set()
if os.path.exists(existing_path):
    raw = open(existing_path, encoding="utf-8").read().strip()
    if raw and raw != "None":
        existing.update(raw.split())

cache_control = "public, max-age=31536000, immutable"
ua = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
synced = 0
skipped = 0
failed = 0

whisper_lock = threading.Lock()
whisper_model = None
whisper_checked = False

def find_crispasr():
    bin_env = os.environ.get("CRISPASR_BIN", "")
    model_env = os.environ.get("CRISPASR_MODEL", "")
    home = os.path.expanduser("~")
    bin_candidates = [bin_env] if bin_env else []
    bin_candidates.extend(sorted(glob.glob(os.path.join(home, "Library", "Application Support", "Earloop", "tools", "crispasr-*", "*", "crispasr")), reverse=True))
    bin_candidates.extend(sorted(glob.glob(os.path.join(home, ".local", "share", "earloop", "tools", "crispasr-*", "*", "crispasr")), reverse=True))
    crisp_bin = next((p for p in bin_candidates if p and os.path.isfile(p) and os.access(p, os.X_OK)), "")

    model_candidates = [model_env] if model_env else []
    for base in [
        os.path.join(home, "Library", "Application Support", "Earloop", "tools", "models"),
        os.path.join(home, ".local", "share", "earloop", "tools", "models"),
    ]:
        for name in ("ggml-large-v3-turbo-q5_0.bin", "ggml-small.en-q5_1.bin", "ggml-small-q5_1.bin"):
            model_candidates.append(os.path.join(base, name))
    crisp_model = next((p for p in model_candidates if p and os.path.isfile(p) and os.path.getsize(p) > 0), "")
    return crisp_bin, crisp_model

crisp_bin, crisp_model = find_crispasr()
if crisp_bin and crisp_model:
    print(f"Using local CrispASR ({os.path.basename(crisp_model)}) for lessons without upstream VTT.")

def get_whisper_model():
    global whisper_model, whisper_checked
    with whisper_lock:
        if not whisper_checked:
            whisper_checked = True
            try:
                from faster_whisper import WhisperModel
                print("Loading faster-whisper small.en (int8) for lessons without VTT subtitles...")
                whisper_model = WhisperModel("small.en", device="cpu", compute_type="int8")
            except Exception as exc:
                print(f"[warn] faster-whisper unavailable ({exc}); will rely on upstream VTT only", file=sys.stderr)
                whisper_model = None
        return whisper_model

def format_vtt_ts(sec):
    ms = int(round(max(0.0, sec) * 1000))
    h, ms = divmod(ms, 3600000)
    m, ms = divmod(ms, 60000)
    s, ms = divmod(ms, 1000)
    return f"{h:02d}:{m:02d}:{s:02d}.{ms:03d}"

def transcribe_with_crispasr(media_path, vtt_path):
    if not (crisp_bin and crisp_model):
        return False
    ldir = os.path.dirname(vtt_path)
    wav_path = os.path.join(ldir, "audio16k.wav")
    out_prefix = os.path.join(ldir, "crisp_out")
    ff = subprocess.run([
        "ffmpeg", "-y", "-loglevel", "error", "-i", media_path,
        "-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", wav_path,
    ], capture_output=True, text=True)
    if ff.returncode != 0 or not os.path.isfile(wav_path):
        return False
    with whisper_lock:
        res = subprocess.run([
            crisp_bin, "-m", crisp_model, "-l", "en", "-sp", "-ovtt",
            "-of", out_prefix, "-f", wav_path,
        ], capture_output=True, text=True)
    gen = out_prefix + ".vtt"
    if res.returncode == 0 and os.path.isfile(gen) and os.path.getsize(gen) > 0:
        shutil.copyfile(gen, vtt_path)
        return True
    return False

def transcribe_to_vtt(media_path, vtt_path):
    if transcribe_with_crispasr(media_path, vtt_path):
        return True
    model = get_whisper_model()
    if model is None:
        return False
    with whisper_lock:
        segments, _ = model.transcribe(
            media_path,
            language="en",
            vad_filter=True,
            beam_size=5,
        )
        lines = ["WEBVTT", ""]
        count = 0
        for seg in segments:
            text = " ".join(seg.text.strip().split())
            if not text:
                continue
            lines.append(f"{format_vtt_ts(seg.start)} --> {format_vtt_ts(seg.end)}")
            lines.append(text)
            lines.append("")
            count += 1
        if count == 0:
            return False
        with open(vtt_path, "w", encoding="utf-8") as fh:
            fh.write("\n".join(lines))
        return True

def upload_file(local_path, key, content_type):
    cmd = [
        "aws", "s3", "cp", local_path, f"s3://{bucket}/{key}",
        "--endpoint-url", endpoint,
        "--content-type", content_type,
        "--cache-control", cache_control,
        "--no-progress",
    ]
    res = subprocess.run(cmd, capture_output=True, text=True)
    if res.returncode != 0:
        raise RuntimeError(res.stderr.strip() or f"aws s3 cp exited {res.returncode}")

def download_from_r2(key, local_path):
    res = subprocess.run([
        "aws", "s3", "cp", f"s3://{bucket}/{key}", local_path,
        "--endpoint-url", endpoint,
        "--no-progress",
    ], capture_output=True, text=True)
    return res.returncode == 0 and os.path.isfile(local_path) and os.path.getsize(local_path) > 0

doh_url = os.environ.get("VOA_DOH_URL", "https://cloudflare-dns.com/dns-query").strip()

def curl_doh_args():
    return ["--doh-url", doh_url] if doh_url else []

def curl_get_text(url):
    res = subprocess.run([
        "curl", "--fail", "--location", "--silent", "--show-error",
        *curl_doh_args(),
        "--retry", "4", "--retry-delay", "5", "--retry-all-errors",
        "--connect-timeout", "30", "--max-time", "90",
        "--user-agent", ua,
        url,
    ], capture_output=True)
    if res.returncode != 0:
        return "", res.stderr.decode("utf-8", "ignore").strip() or f"curl exited {res.returncode}"
    return res.stdout.decode("utf-8", "ignore"), ""

def curl_download(url, dest, max_time="300"):
    res = subprocess.run([
        "curl", "--fail", "--location", "--silent", "--show-error",
        *curl_doh_args(),
        "--retry", "4", "--retry-delay", "5", "--retry-all-errors",
        "--connect-timeout", "30", "--max-time", max_time,
        "--user-agent", ua,
        "--output", dest, url,
    ], capture_output=True, text=True)
    if res.returncode == 0 and os.path.isfile(dest) and os.path.getsize(dest) > 0:
        return True, ""
    return False, res.stderr.strip() or f"curl exited {res.returncode}"

def extract_voa_media(page_html, page_url):
    """Extract the primary lesson MP4 (preferring 720p) and optional VTT URL from a VOA Pangea page."""
    unescaped = html_lib.unescape(page_html).replace(r"\/", "/")

    # Prefer URLs inside the first media player block (main dialogue video, before speaking/pronunciation clips).
    player_matches = list(re.finditer(r'class="[^"]*c-mmp[^"]*"', unescaped))
    search_regions = []
    if player_matches:
        start = player_matches[0].start()
        end = player_matches[1].start() if len(player_matches) > 1 else min(len(unescaped), start + 40000)
        search_regions.append(unescaped[start:end])
    search_regions.append(unescaped)

    mp4_re = re.compile(r'https://(?:av\.voanews\.com|voa-video-ns\.akamaized\.net|[^\s"\'<>\\]*akamaized\.net)/[^\s"\'<>\\]+\.mp4(?:\?[^\s"\'<>\\]*)?')
    vtt_re = re.compile(r'https?://[^\s"\'<>\\]+\.vtt(?:\?[^\s"\'<>\\]*)?')

    mp4_url = ""
    vtt_url = ""

    def score_mp4(u):
        low = u.lower()
        if "_720p" in low or "720p" in low:
            return (0, -len(u))
        if "_hq" in low or "_480p" in low or "480p" in low:
            return (1, -len(u))
        if "_360p" in low or "360p" in low:
            return (2, -len(u))
        if "_1080p" in low or "1080p" in low:
            return (3, -len(u))
        if "_mobile" in low or "_240p" in low:
            return (4, -len(u))
        return (1, -len(u))

    for region in search_regions:
        found = []
        for m in mp4_re.findall(region):
            if m not in found:
                found.append(m)
        if found:
            # Group by base filename stem (before _720p/_hq/_360p/_mobile) and keep the FIRST video's group
            def stem_of(u):
                path = urllib.parse.urlparse(u).path
                return re.sub(r'_(?:1080p|720p|480p|360p|240p|hq|mobile)\.mp4$', '', path, flags=re.I)
            first_stem = stem_of(found[0])
            group = [u for u in found if stem_of(u) == first_stem]
            group.sort(key=score_mp4)
            mp4_url = group[0]
            break

    for region in search_regions:
        vtts = vtt_re.findall(region)
        if vtts:
            vtt_url = vtts[0]
            break

    # Some article pages embed the main video via /embed/player/0/<id>.html or /a/<id>.html iframe
    if not mp4_url:
        emb = re.search(r'(https://learningenglish\.voanews\.com/embed/player/[^\s"\'<>]+|/embed/player/[^\s"\'<>]+)', unescaped)
        if emb:
            emb_url = urllib.parse.urljoin(page_url, emb.group(1))
            emb_html, _ = curl_get_text(emb_url)
            if emb_html:
                emb_unesc = html_lib.unescape(emb_html).replace(r"\/", "/")
                found = mp4_re.findall(emb_unesc)
                if found:
                    found.sort(key=score_mp4)
                    mp4_url = found[0]
                if not vtt_url:
                    vtts = vtt_re.findall(emb_unesc)
                    if vtts:
                        vtt_url = vtts[0]

    return mp4_url, vtt_url

def sync_lesson(lesson):
    s = k = f = 0
    errs = []
    vkey, skey, tkey = lesson["videoKey"], lesson["subtitleKey"], lesson["thumbKey"]
    need_video = force or vkey not in existing
    need_sub = force or skey not in existing
    need_thumb = force or tkey not in existing

    if not need_video and not need_sub and not need_thumb:
        return 0, 3, 0, []

    ldir = tempfile.mkdtemp(dir=workdir, prefix=f"voa-{lesson['videoId']}-")
    try:
        if need_thumb:
            thumb_path = os.path.join(ldir, "thumb.jpg")
            ok, err = curl_download(lesson["thumbUrl"], thumb_path, max_time="120")
            if ok:
                upload_file(thumb_path, tkey, "image/jpeg")
                s += 1
            else:
                f += 1
                errs.append(f"{tkey}: {err}")
        else:
            k += 1

        mp4_path = os.path.join(ldir, "lesson.mp4")
        vtt_path = os.path.join(ldir, "lesson.vtt")
        have_local_mp4 = False

        if need_video or need_sub:
            # Fast & stable path when YouTube cookies are available: fetch official 720p MP4 + official English VTT directly from YouTube.
            yt_tried = False
            yt_err = ""
            if ytdlp_bin and yt_cookie_args:
                yt_tried = True
                yt_cmd = [
                    ytdlp_bin, "--no-warnings", "--no-playlist",
                    "--socket-timeout", "30", "--retries", "4",
                    "--sleep-requests", "1",
                    *yt_cookie_args,
                    "--output", os.path.join(ldir, "lesson.%(ext)s"),
                ]
                if need_video:
                    yt_cmd.extend([
                        "-f", "bestvideo[height<=720][vcodec^=avc1]+bestaudio[ext=m4a]/best[height<=720][ext=mp4]/best",
                        "--merge-output-format", "mp4",
                    ])
                else:
                    yt_cmd.append("--skip-download")
                if need_sub:
                    yt_cmd.extend([
                        "--write-subs", "--write-auto-subs",
                        "--sub-langs", "en,en-US,en-orig",
                        "--sub-format", "vtt", "--convert-subs", "vtt",
                    ])
                yt_cmd.append(lesson["watchUrl"])
                res = subprocess.run(yt_cmd, capture_output=True, text=True)
                if res.returncode != 0:
                    msg = (res.stderr or res.stdout).strip().splitlines()
                    yt_err = msg[-1] if msg else f"yt-dlp yt exited {res.returncode}"

            page_url = lesson.get("pageUrl", "")
            mp4_url = ""
            vtt_url = ""
            page_err = ""
            need_voa_page = (need_video and not (os.path.isfile(mp4_path) and os.path.getsize(mp4_path) > 0)) or (
                need_sub and not glob.glob(os.path.join(ldir, "lesson*.vtt")) and not yt_tried
            )
            if need_voa_page and page_url:
                page_html, page_err = curl_get_text(page_url)
                if page_html:
                    mp4_url, vtt_url = extract_voa_media(page_html, page_url)

            # 1. Obtain video MP4 (YouTube if cookies provided -> VOA CDN -> yt-dlp on VOA page)
            if need_video:
                video_ok = os.path.isfile(mp4_path) and os.path.getsize(mp4_path) > 0
                last_err = yt_err or page_err or "no MP4 found on VOA page"
                if not video_ok and mp4_url:
                    video_ok, last_err = curl_download(mp4_url, mp4_path, max_time="600")
                if not video_ok and ytdlp_bin and page_url:
                    res = subprocess.run([
                        ytdlp_bin, "--no-warnings", "--playlist-items", "1",
                        "--socket-timeout", "30", "--retries", "4",
                        "-f", "best[height<=720][ext=mp4]/best[ext=mp4]/best",
                        "--merge-output-format", "mp4",
                        "--write-subs", "--sub-langs", "en,en-US", "--sub-format", "vtt",
                        "--output", os.path.join(ldir, "lesson.%(ext)s"),
                        page_url,
                    ], capture_output=True, text=True)
                    if res.returncode == 0 and os.path.isfile(mp4_path) and os.path.getsize(mp4_path) > 0:
                        video_ok = True
                    else:
                        msg = (res.stderr or res.stdout).strip().splitlines()
                        last_err = msg[-1] if msg else f"yt-dlp voa exited {res.returncode}"

                if video_ok:
                    upload_file(mp4_path, vkey, "video/mp4")
                    existing.add(vkey)
                    have_local_mp4 = True
                    s += 1
                else:
                    f += 1
                    errs.append(f"{vkey}: {last_err}")
            else:
                k += 1

            # 2. Obtain WebVTT subtitle (downloaded VTT -> VOA VTT -> CrispASR / faster-whisper transcription of MP4)
            if need_sub:
                sub_ok = False
                sub_err = ""
                vtts = sorted(glob.glob(os.path.join(ldir, "lesson*.vtt")))
                if vtts and os.path.getsize(vtts[0]) > 0:
                    shutil.copyfile(vtts[0], vtt_path)
                    sub_ok = True
                if not sub_ok and vtt_url:
                    ok, sub_err = curl_download(vtt_url, vtt_path, max_time="60")
                    if ok and "WEBVTT" in open(vtt_path, encoding="utf-8", errors="ignore").read(64):
                        sub_ok = True
                if not sub_ok:
                    if not have_local_mp4 and (vkey in existing):
                        have_local_mp4 = download_from_r2(vkey, mp4_path)
                    if not have_local_mp4:
                        sub_err = "no MP4 available to transcribe"
                    elif transcribe_to_vtt(mp4_path, vtt_path):
                        sub_ok = True
                    else:
                        sub_err = sub_err or "no VTT on VOA page and transcription unavailable"

                if sub_ok:
                    upload_file(vtt_path, skey, "text/vtt; charset=utf-8")
                    existing.add(skey)
                    s += 1
                else:
                    f += 1
                    errs.append(f"{skey}: {sub_err}")
            else:
                k += 1
        else:
            k += 2
    except Exception as exc:
        f += 1
        errs.append(f"{lesson['key']}: {exc}")
    finally:
        shutil.rmtree(ldir, ignore_errors=True)
    return s, k, f, errs

workers = max(1, int(os.environ.get("VOA_SYNC_WORKERS", "1")))
max_passes = max(1, int(os.environ.get("VOA_RETRY_PASSES", "3")))
source_label = "YouTube (browser/file cookies, VOA fallback)" if yt_cookie_args else "VOA official pages"
pending = list(lessons)

for attempt in range(1, max_passes + 1):
    if not pending:
        break
    if attempt > 1:
        print(f"\nRetry pass {attempt}/{max_passes}: retrying {len(pending)} failed lesson(s) after 5s...", flush=True)
        time.sleep(5)
    else:
        print(f"Syncing {len(pending)} VOA Let's Learn English lessons from {source_label} ({workers} worker(s))...", flush=True)

    next_pending = []
    pass_failed = 0
    with concurrent.futures.ThreadPoolExecutor(max_workers=workers) as pool:
        for i, (lesson, (s, k, f, errs)) in enumerate(zip(pending, pool.map(sync_lesson, pending)), 1):
            synced += s
            if attempt == 1:
                skipped += k
            if f > 0:
                pass_failed += f
                next_pending.append(lesson)
                for e in errs:
                    print(f"[fail] {e}", file=sys.stderr, flush=True)
            print(f"  voa-lle pass {attempt} progress: {i}/{len(pending)} lessons (synced={synced} skipped={skipped} pass_failed={pass_failed})", flush=True)

    pending = next_pending
    failed = pass_failed

with open(stats_path, "w", encoding="utf-8") as fh:
    json.dump({"synced": synced, "skipped": skipped, "failed": failed}, fh)
PY

  local s k f
  read -r s k f < <(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); print(d["synced"], d["skipped"], d["failed"])' "$stats_file")
  total_synced=$((total_synced + s))
  total_skipped=$((total_skipped + k))
  total_failed=$((total_failed + f))
}

case "$scope" in
  all)
    sync_pinned all
    sync_yt_dlp
    sync_nce
    sync_voa_lle
    ;;
  models)
    sync_pinned models
    ;;
  tools)
    sync_pinned tools
    sync_yt_dlp
    ;;
  yt-dlp)
    sync_yt_dlp
    ;;
  nce)
    sync_nce
    ;;
  voa-lle)
    sync_voa_lle
    ;;
esac

if [[ "$dry_run" == "true" ]]; then
  echo "Dry run complete (scope=$scope)."
  exit 0
fi

echo "Summary: synced=$total_synced skipped=$total_skipped failed=$total_failed"
if [[ "$total_failed" -gt 0 ]]; then
  exit 1
fi
