#!/usr/bin/env bash
# Identity rules and signature checks. Fixture text stands in for codesign;
# a stub stands in for security. No certificate, keychain, or app.
set -euo pipefail

cd "$(dirname "$0")/.."
# shellcheck source=scripts/macos-sign.sh
source ./scripts/macos-sign.sh

unset EARLOOP_MACOS_SIGN_IDENTITY EARLOOP_MACOS_TEAM_ID MACOS_CERTIFICATE MACOS_CERTIFICATE_PASSWORD
unset EARLOOP_CODESIGN EARLOOP_CODESIGN_LOG EARLOOP_CODESIGN_DISPLAY EARLOOP_CODESIGN_REQUIREMENT
unset EARLOOP_CODESIGN_VERIFY_STATUS GITHUB_ACTIONS RUNNER_TEMP EARLOOP_SECURITY_LOG EARLOOP_SECURITY_IMPORT_FAIL

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
ok=0
fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
pass() { ok=$((ok + 1)); }

bundle_id=$(python3 -c 'import json; print(json.load(open("mygo.json", encoding="utf-8"))["identifier"])')
[[ -n "$bundle_id" ]] || fail "mygo.json has no identifier"
team=ABCDE12345
identity="Developer ID Application: Jane Doe (${team})"

# $1 identity (empty unsets), $2 team, $3 expected stdout. Failure is a failed test.
id_ok() {
  unset EARLOOP_MACOS_SIGN_IDENTITY EARLOOP_MACOS_TEAM_ID
  [[ -z "${1-}" ]] || EARLOOP_MACOS_SIGN_IDENTITY=$1
  [[ -z "${2-}" ]] || EARLOOP_MACOS_TEAM_ID=$2
  local got
  got=$(macos_sign_identity 2>"$tmp/err") || fail "identity [$1] [$2]: $(cat "$tmp/err")"
  [[ "$got" == "$3" && ! -s "$tmp/err" ]] || fail "got [$got] want [$3] stderr [$(cat "$tmp/err")]"
  pass
}

# $3 is a substring required in the error. Must not print "-" (ad hoc fallback).
id_bad() {
  unset EARLOOP_MACOS_SIGN_IDENTITY EARLOOP_MACOS_TEAM_ID
  [[ -z "${1-}" ]] || EARLOOP_MACOS_SIGN_IDENTITY=$1
  [[ -z "${2-}" ]] || EARLOOP_MACOS_TEAM_ID=$2
  local got
  if got=$(macos_sign_identity 2>"$tmp/err"); then
    fail "accepted [$1] [$2] as [$got]"
  fi
  [[ "$got" != "-" ]] || fail "fell back to ad hoc for [$1] [$2]"
  case "$(cat "$tmp/err")" in
    *"$3"*) ;;
    *) fail "missing [$3] for [$1] [$2]: $(cat "$tmp/err")" ;;
  esac
  pass
}

id_ok "" "" "-"
id_ok "   " "   " "-"
id_ok "  ${identity}  " "  ${team}  " "$identity"
id_ok "Developer ID Application: Doe (US) (${team})" "$team" "Developer ID Application: Doe (US) (${team})"
id_bad "$identity" "" "EARLOOP_MACOS_TEAM_ID"
id_bad "" "$team" "EARLOOP_MACOS_SIGN_IDENTITY"
id_bad "-" "$team" "Developer ID Application"
id_bad "Apple Development: Jane Doe (${team})" "$team" "Developer ID Application"
id_bad "$identity" "abcde12345" "10-character"
id_bad "$identity" "ABCDEFGHIJ" "ABCDEFGHIJ"
id_bad "Developer ID Application: (${team})" "$team" "Developer ID Application"
id_bad "Developer ID Application:   (${team})" "$team" "certificate name"

must_say() {
  local file=$1 phrase
  shift
  for phrase in "$@"; do
    case "$(cat "$file")" in
      *"$phrase"*) ;;
      *) fail "$(basename "$file") missing [${phrase}]" ;;
    esac
  done
}

macos_sign_warn_unconfigured >"$tmp/warn-out" 2>"$tmp/warn"
[[ ! -s "$tmp/warn-out" ]] || fail "ad hoc warning wrote to stdout"
must_say "$tmp/warn" cdhash "ad hoc" "Files and Folders" "another app" "not control of Chrome" \
  "does not guarantee" EARLOOP_MACOS_SIGN_IDENTITY EARLOOP_MACOS_TEAM_ID "not notarized"
pass
macos_sign_note_configured "$identity" >"$tmp/note-out" 2>"$tmp/note"
[[ ! -s "$tmp/note-out" ]] || fail "configured note wrote to stdout"
must_say "$tmp/note" "$identity" "disk image" "update archive" "Files and Folders" "does not guarantee" "not notarized"
pass

cat > "$tmp/display" <<EOF
Executable=/tmp/Earloop.app/Contents/MacOS/Earloop
Identifier=${bundle_id}
Format=app bundle with Mach-O thin (arm64)
CodeDirectory v=20500 size=100 flags=0x10000(runtime) hashes=1+2 location=embedded
Signature size=9000
Authority=${identity}
Timestamp=Dec 10, 2026 at 12:00:00
TeamIdentifier=${team}
EOF
cat > "$tmp/req" <<EOF
Executable=/tmp/Earloop.app/Contents/MacOS/Earloop
designated => identifier "${bundle_id}" and anchor apple generic and certificate 1[field.1.2.840.113635.100.6.2.6] /* exists */ and certificate leaf[field.1.2.840.113635.100.6.1.13] /* exists */ and certificate leaf[subject.OU] = ${team}
EOF
sed "s/subject.OU] = ${team}/subject.OU] = \"${team}\"/" "$tmp/req" > "$tmp/req-quoted"
sed 's/flags=0x10000(runtime)/flags=0x0(none)/' "$tmp/display" > "$tmp/no-runtime"
grep -v '^Timestamp=' "$tmp/display" > "$tmp/signed-time"
printf 'Signed Time=Dec 10, 2026 at 12:00:00\n' >> "$tmp/signed-time"
cat > "$tmp/adhoc-req" <<EOF
designated => identifier "${bundle_id}" and cdhash H"0123456789abcdef0123456789abcdef01234567"
EOF
cat > "$tmp/other-team-req" <<EOF
designated => identifier "${bundle_id}" and certificate leaf[subject.OU] = "ZZZZZZZZZZ"
EOF
cat > "$tmp/dmg-display" <<EOF
Executable=/tmp/Earloop.dmg
Format=disk image
Authority=${identity}
Timestamp=Dec 10, 2026 at 12:00:00
TeamIdentifier=${team}
EOF
cat > "$tmp/dmg-req" <<EOF
designated => identifier "Earloop" and anchor apple generic and certificate leaf[subject.OU] = ${team}
EOF

mkdir -p "$tmp/stub" "$tmp/payload/Earloop.app/Contents" "$tmp/runner"
printf 'x\n' > "$tmp/payload/Earloop.app/Contents/Info.plist"
tar -czf "$tmp/update.tar.gz" -C "$tmp/payload" Earloop.app
tar -czf "$tmp/empty.tar.gz" -C "$tmp" warn-out
cat > "$tmp/stub/codesign" <<'EOF'
#!/bin/bash
printf '%s\n' "$*" >> "${EARLOOP_CODESIGN_LOG:?}"
if [[ "$1" == "--verify" ]]; then
  exit "${EARLOOP_CODESIGN_VERIFY_STATUS:-0}"
fi
if [[ " $* " == *" -r- "* ]]; then
  cat "${EARLOOP_CODESIGN_REQUIREMENT:?}"
  exit 0
fi
if [[ "$1" == "--display" ]]; then
  cat "${EARLOOP_CODESIGN_DISPLAY:?}"
  exit 0
fi
printf 'unexpected codesign args: %s\n' "$*" >&2
exit 9
EOF
cat > "$tmp/stub/security" <<'EOF'
#!/bin/bash
printf '%s\n' "$*" >> "${EARLOOP_SECURITY_LOG:?}"
[[ "$1" == "import" && -n "${EARLOOP_SECURITY_IMPORT_FAIL-}" ]] && exit 1
exit 0
EOF
chmod +x "$tmp/stub/codesign" "$tmp/stub/security"
sec=$(PATH="$tmp/stub:/usr/bin:/bin" command -v security)
[[ "$sec" == "$tmp/stub/security" ]] || fail "security stub is not first on PATH: ${sec}"

export EARLOOP_CODESIGN="$tmp/stub/codesign" EARLOOP_CODESIGN_LOG="$tmp/codesign.log"
export EARLOOP_CODESIGN_DISPLAY="$tmp/display" EARLOOP_CODESIGN_REQUIREMENT="$tmp/req"
export EARLOOP_MACOS_SIGN_IDENTITY="$identity" EARLOOP_MACOS_TEAM_ID="$team"
: > "$EARLOOP_CODESIGN_LOG"

# $1 needle. Remaining args are a command that must fail with that stderr.
reject() {
  local needle=$1
  shift
  if "$@" >"$tmp/out" 2>"$tmp/err"; then
    fail "accepted: $*"
  fi
  case "$(cat "$tmp/err")" in
    *"$needle"*) ;;
    *) fail "missing [$needle]: $(cat "$tmp/err")" ;;
  esac
  pass
}

macos_sign_verify_app "$tmp/payload/Earloop.app" "$bundle_id" >/dev/null 2>"$tmp/err" || fail "verify_app: $(cat "$tmp/err")"
[[ ! -s "$tmp/err" ]] || fail "verify_app wrote stderr: $(cat "$tmp/err")"
must_say "$EARLOOP_CODESIGN_LOG" "--verify --deep --strict" "-R " "identifier \"${bundle_id}\"" \
  "1.2.840.113635.100.6.1.13" "--display -r-"
pass
EARLOOP_CODESIGN_REQUIREMENT=$tmp/req-quoted
macos_sign_verify_app "$tmp/payload/Earloop.app" "$bundle_id" >/dev/null 2>"$tmp/err" || fail "quoted team: $(cat "$tmp/err")"
pass
export EARLOOP_CODESIGN_VERIFY_STATUS=1
reject "codesign rejected" macos_sign_verify_app "$tmp/payload/Earloop.app" "$bundle_id"
unset EARLOOP_CODESIGN_VERIFY_STATUS
EARLOOP_CODESIGN_DISPLAY=$tmp/no-runtime EARLOOP_CODESIGN_REQUIREMENT=$tmp/req
reject "hardened runtime" macos_sign_verify_app "$tmp/payload/Earloop.app" "$bundle_id"
EARLOOP_CODESIGN_DISPLAY=$tmp/signed-time
reject "secure timestamp" macos_sign_verify_app "$tmp/payload/Earloop.app" "$bundle_id"
EARLOOP_CODESIGN_DISPLAY=$tmp/display EARLOOP_CODESIGN_REQUIREMENT=$tmp/adhoc-req
reject "cdhash" macos_sign_verify_app "$tmp/payload/Earloop.app" "$bundle_id"
EARLOOP_CODESIGN_REQUIREMENT=$tmp/other-team-req
reject "does not name team" macos_sign_verify_app "$tmp/payload/Earloop.app" "$bundle_id"

: > "$EARLOOP_CODESIGN_LOG"
EARLOOP_CODESIGN_DISPLAY=$tmp/dmg-display EARLOOP_CODESIGN_REQUIREMENT=$tmp/dmg-req
macos_sign_verify_dmg "$tmp/Earloop.dmg" >/dev/null 2>"$tmp/err" || fail "verify_dmg: $(cat "$tmp/err")"
must_say "$EARLOOP_CODESIGN_LOG" "--verify --strict" "1.2.840.113635.100.6.1.13"
if grep -q -- '--deep' "$EARLOOP_CODESIGN_LOG" || grep -q -F "identifier \"${bundle_id}\"" "$EARLOOP_CODESIGN_LOG"; then
  fail "disk image verify used --deep or the app bundle id"
fi
pass

: > "$EARLOOP_CODESIGN_LOG"
EARLOOP_CODESIGN_DISPLAY=$tmp/display EARLOOP_CODESIGN_REQUIREMENT=$tmp/req
macos_sign_verify_update_archive "$tmp/update.tar.gz" "$bundle_id" >/dev/null 2>"$tmp/err" || fail "update archive: $(cat "$tmp/err")"
grep -q -- '--verify --deep --strict' "$EARLOOP_CODESIGN_LOG" || fail "update archive skipped the app check"
pass
reject "has no Earloop.app" macos_sign_verify_update_archive "$tmp/empty.tar.gz" "$bundle_id"
EARLOOP_CODESIGN_REQUIREMENT=$tmp/adhoc-req
reject "cdhash" macos_sign_verify_update_archive "$tmp/update.tar.gz" "$bundle_id"

security_log=$tmp/security.log
cert=$(printf 'not-a-certificate' | base64 | tr -d '\n')
run_import() {
  env -u EARLOOP_CODESIGN \
    PATH="$tmp/stub:/usr/bin:/bin" EARLOOP_SECURITY_LOG="$security_log" "$@" \
    ./scripts/macos-sign-ci.sh >"$tmp/import-out" 2>"$tmp/import-err"
}
no_security() {
  [[ ! -s "$security_log" ]] || fail "$1 called security"
}

unset EARLOOP_MACOS_SIGN_IDENTITY EARLOOP_MACOS_TEAM_ID MACOS_CERTIFICATE MACOS_CERTIFICATE_PASSWORD
unset GITHUB_ACTIONS RUNNER_TEMP EARLOOP_SECURITY_IMPORT_FAIL
: > "$security_log"
run_import
no_security "unconfigured import"
[[ ! -s "$tmp/import-out" && ! -s "$tmp/import-err" ]] || fail "unconfigured import produced output"
pass
: > "$security_log"
if run_import EARLOOP_MACOS_SIGN_IDENTITY="Developer ID Application: Secret Name (${team})"; then
  fail "partial CI configuration was accepted"
fi
no_security "partial import"
must_say "$tmp/import-err" EARLOOP_MACOS_TEAM_ID MACOS_CERTIFICATE MACOS_CERTIFICATE_PASSWORD
case "$(cat "$tmp/import-err")" in
  *"Secret Name"*) fail "partial CI error leaked the identity" ;;
esac
pass
: > "$security_log"
if run_import EARLOOP_MACOS_SIGN_IDENTITY="$identity" EARLOOP_MACOS_TEAM_ID="$team" \
  MACOS_CERTIFICATE="$cert" MACOS_CERTIFICATE_PASSWORD="CANARY-PASSWORD-VALUE"; then
  fail "import ran outside GitHub Actions"
fi
no_security "import outside GitHub Actions"
must_say "$tmp/import-err" "outside GitHub Actions"
pass
: > "$security_log"
run_import GITHUB_ACTIONS=true RUNNER_TEMP="$tmp/runner" \
  EARLOOP_MACOS_SIGN_IDENTITY="$identity" EARLOOP_MACOS_TEAM_ID="$team" \
  MACOS_CERTIFICATE="$cert" MACOS_CERTIFICATE_PASSWORD="CANARY-PASSWORD-VALUE" \
  || fail "CI import failed: $(cat "$tmp/import-err")"
[[ ! -e "$tmp/runner/certificate.p12" ]] || fail "certificate file was left behind"
must_say "$security_log" "create-keychain" "set-keychain-settings" "unlock-keychain" "import" \
  "-T /usr/bin/codesign" "set-key-partition-list" "apple-tool:,apple:" "list-keychains"
case "$(cat "$tmp/import-out" "$tmp/import-err")" in
  *"CANARY-PASSWORD-VALUE"*|*"not-a-certificate"*|*"${cert}"*) fail "import printed certificate material" ;;
esac
pass
: > "$security_log"
if run_import GITHUB_ACTIONS=true RUNNER_TEMP="$tmp/runner" EARLOOP_SECURITY_IMPORT_FAIL=1 \
  EARLOOP_MACOS_SIGN_IDENTITY="$identity" EARLOOP_MACOS_TEAM_ID="$team" \
  MACOS_CERTIFICATE="$cert" MACOS_CERTIFICATE_PASSWORD="CANARY-PASSWORD-VALUE"; then
  fail "failed security import was ignored"
fi
[[ ! -e "$tmp/runner/certificate.p12" ]] || fail "certificate file remained after a failed import"
pass

if grep -n -- '-sign=-' scripts/package-macos.sh; then
  fail "package-macos.sh still hardcodes -sign=-"
fi
for needle in macos_sign_identity macos_sign_warn_unconfigured macos_sign_verify_app \
  macos_sign_verify_dmg macos_sign_verify_update_archive; do
  grep -q "$needle" scripts/package-macos.sh || fail "package-macos.sh missing ${needle}"
done
# shellcheck disable=SC2016
grep -q -F 'earloop-${version}-${arch}.dmg' scripts/package-macos.sh || fail "disk image source name"
# shellcheck disable=SC2016
grep -q -F 'earloop-${version}-darwin-${arch}.tar.gz' scripts/package-macos.sh || fail "update archive name"
# shellcheck disable=SC2016
grep -q -F -- '-sign "$identity"' scripts/package-macos.sh || fail "identity is not passed to mygo"
pass

for doc in README.md docs/details.md .github/workflows/release.yml; do
  grep -q 'Files and Folders\|文件与文件夹' "$doc" || fail "${doc} does not name Files and Folders"
  grep -q 'not control of Chrome\|不是自动化控制 Chrome' "$doc" || fail "${doc} still describes controlling Chrome"
  grep -q 'does not guarantee\|不能保证' "$doc" || fail "${doc} guarantees the permission"
done
if grep -n -E 'keep them|可以保留这些|允许 Earloop 控制 Chrome|automation access' \
  README.md docs/details.md .github/workflows/release.yml scripts/macos-sign.sh scripts/package-macos.sh; then
  fail "old permission claim remains"
fi
pass

./scripts/package-offline-speech_test.sh
pass

printf 'ok %s\n' "$ok"
