#!/usr/bin/env bash
# Sourced by the macOS packager. Picks the codesign identity and checks the
# signature MyGo already produced. Incomplete configuration fails; this file
# never substitutes an ad hoc signature.
#
# Leave EARLOOP_MACOS_SIGN_IDENTITY and EARLOOP_MACOS_TEAM_ID unset for ad hoc.
# Set both for one Developer ID Application identity. On GitHub Actions,
# scripts/macos-sign-ci.sh also needs MACOS_CERTIFICATE and
# MACOS_CERTIFICATE_PASSWORD.
#
# MyGo signs the app (hardened runtime and a secure timestamp), then the disk
# image with `codesign --force --timestamp --sign`, then writes the update as
# a gzip tar whose root entry is Earloop.app. Verification uses codesign
# --verify -R for the Developer ID requirement. The designated requirement is
# read only to reject a cdhash binding.

macos_sign_trim() {
  printf '%s' "$1" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//'
}

# Prints "-" when signing is not configured, or the Developer ID Application
# identity. On a partial or invalid configuration, prints the reason to stderr
# and returns 1.
macos_sign_identity() {
  local identity team rest name
  identity=$(macos_sign_trim "${EARLOOP_MACOS_SIGN_IDENTITY-}")
  team=$(macos_sign_trim "${EARLOOP_MACOS_TEAM_ID-}")
  if [[ -z "$identity" && -z "$team" ]]; then
    printf '%s\n' "-"
    return 0
  fi
  if [[ -z "$identity" || -z "$team" ]]; then
    echo "Developer ID signing needs both EARLOOP_MACOS_SIGN_IDENTITY and EARLOOP_MACOS_TEAM_ID." >&2
    return 1
  fi
  if [[ ! "$team" =~ ^[A-Z0-9]{10}$ ]]; then
    echo "EARLOOP_MACOS_TEAM_ID must be the 10-character Apple team ID." >&2
    return 1
  fi
  case "$identity" in
    "Developer ID Application: "*" ($team)") ;;
    *)
      echo "EARLOOP_MACOS_SIGN_IDENTITY must be \"Developer ID Application: Name ($team)\"." >&2
      return 1
      ;;
  esac
  rest=${identity#"Developer ID Application: "}
  name=$(macos_sign_trim "${rest%" ($team)"}")
  if [[ -z "$name" || "$name" == "($team)" ]]; then
    echo "EARLOOP_MACOS_SIGN_IDENTITY is missing the certificate name." >&2
    return 1
  fi
  printf '%s\n' "$identity"
}

macos_sign_warn_unconfigured() {
  cat >&2 <<'EOF'
macOS package is ad hoc signed (-sign -). Its designated requirement is this build's cdhash, so macOS treats each build as a different program. The Files and Folders permission to read another app's data has to be granted again after an update. That permission is not control of Chrome. Set EARLOOP_MACOS_SIGN_IDENTITY to "Developer ID Application: Name (TEAMID)" and EARLOOP_MACOS_TEAM_ID to that team to sign with one Developer ID. A stable identity does not guarantee that macOS keeps the permission. This package is not notarized.
EOF
}

macos_sign_note_configured() {
  printf 'Signing with %s. This identity signs the app and the disk image; the app inside the update archive is checked for the same identity. A stable Developer ID does not guarantee that macOS keeps the Files and Folders permission after an update. This package is not notarized.\n' "$1" >&2
}

# Prints "unconfigured" or "ready". A partial CI configuration fails.
# Certificate material is never printed.
macos_sign_ci_status() {
  local identity team cert password n=0 missing=""
  identity=$(macos_sign_trim "${EARLOOP_MACOS_SIGN_IDENTITY-}")
  team=$(macos_sign_trim "${EARLOOP_MACOS_TEAM_ID-}")
  cert=$(macos_sign_trim "${MACOS_CERTIFICATE-}")
  password=$(macos_sign_trim "${MACOS_CERTIFICATE_PASSWORD-}")
  if [[ -n "$identity" ]]; then n=$((n + 1)); else missing="${missing} EARLOOP_MACOS_SIGN_IDENTITY"; fi
  if [[ -n "$team" ]]; then n=$((n + 1)); else missing="${missing} EARLOOP_MACOS_TEAM_ID"; fi
  if [[ -n "$cert" ]]; then n=$((n + 1)); else missing="${missing} MACOS_CERTIFICATE"; fi
  if [[ -n "$password" ]]; then n=$((n + 1)); else missing="${missing} MACOS_CERTIFICATE_PASSWORD"; fi
  if [[ "$n" -eq 0 ]]; then
    printf '%s\n' "unconfigured"
    return 0
  fi
  if [[ "$n" -ne 4 ]]; then
    echo "Developer ID signing on CI is incomplete (missing:${missing})." >&2
    return 1
  fi
  macos_sign_identity >/dev/null || return 1
  printf '%s\n' "ready"
}

macos_codesign() {
  "${EARLOOP_CODESIGN:-codesign}" "$@"
}

# Requirement evaluated by codesign --verify -R. An empty bundle id is the
# disk image: MyGo signs the image file, whose identifier is not the app's.
macos_sign_requirement() {
  local bundle_id=$1 team=$2 cert
  cert="anchor apple generic and certificate 1[field.1.2.840.113635.100.6.2.6] exists and certificate leaf[field.1.2.840.113635.100.6.1.13] exists and certificate leaf[subject.OU] = \"${team}\""
  if [[ -n "$bundle_id" ]]; then
    printf 'identifier "%s" and %s\n' "$bundle_id" "$cert"
    return 0
  fi
  printf '%s\n' "$cert"
}

# text is codesign --display -r- output. kind "app" also requires the bundle id.
# cdhash is matched case-sensitively; codesign's CDHash field is not that keyword.
macos_sign_check_designated() {
  local text=$1 kind=$2 bundle_id=$3 team=$4
  case "$text" in
    *"designated =>"*) ;;
    *)
      echo "Signature has no designated requirement." >&2
      return 1
      ;;
  esac
  case "$text" in
    *cdhash*)
      echo "Designated requirement is tied to cdhash." >&2
      return 1
      ;;
  esac
  if [[ "$kind" == app ]]; then
    case "$text" in
      *"identifier \"${bundle_id}\""*) ;;
      *)
        echo "Designated requirement does not name ${bundle_id}." >&2
        return 1
        ;;
    esac
  fi
  if ! printf '%s\n' "$text" | grep -Eq "subject\\.OU\\] = \"?${team}\"?([^A-Z0-9]|\$)"; then
    echo "Designated requirement does not name team ${team}." >&2
    return 1
  fi
}

# kind is "app" or "dmg". The app check includes --deep and the hardened runtime.
macos_sign_verify_sealed() {
  local path=$1 kind=$2 bundle_id=$3 team req display
  team=$(macos_sign_trim "${EARLOOP_MACOS_TEAM_ID-}")
  if [[ "$kind" == app ]]; then
    req=$(macos_sign_requirement "$bundle_id" "$team")
    macos_codesign --verify --deep --strict -R "$req" "$path" || {
      echo "codesign rejected ${path}." >&2
      return 1
    }
  else
    req=$(macos_sign_requirement "" "$team")
    macos_codesign --verify --strict -R "$req" "$path" || {
      echo "codesign rejected ${path}." >&2
      return 1
    }
  fi
  display=$(macos_codesign --display --verbose=4 "$path" 2>&1) || {
    printf '%s\n' "$display" >&2
    echo "codesign could not read the signature of ${path}." >&2
    return 1
  }
  if [[ "$kind" == app ]]; then
    case "$display" in
      *"(runtime"*) ;;
      *)
        echo "App signature has no hardened runtime." >&2
        return 1
        ;;
    esac
  fi
  # Timestamp= is the secure timestamp from --timestamp. Signed Time= is not.
  case "$display" in
    *Timestamp=*) ;;
    *)
      echo "Signature has no secure timestamp." >&2
      return 1
      ;;
  esac
  display=$(macos_codesign --display -r- "$path" 2>&1) || {
    printf '%s\n' "$display" >&2
    echo "codesign could not read the designated requirement of ${path}." >&2
    return 1
  }
  macos_sign_check_designated "$display" "$kind" "$bundle_id" "$team"
}

macos_sign_verify_app() {
  macos_sign_verify_sealed "$1" app "$2"
}

macos_sign_verify_dmg() {
  macos_sign_verify_sealed "$1" dmg ""
}

# MyGo's update archive is gzip tar with Earloop.app at the root. The app
# inside must satisfy the same Developer ID checks as the packaged app.
macos_sign_verify_update_archive() {
  local archive=$1 bundle_id=$2 tmp status=0
  tmp=$(mktemp -d)
  if ! tar -xzf "$archive" -C "$tmp"; then
    echo "Could not read update archive ${archive}." >&2
    rm -rf "$tmp"
    return 1
  fi
  if [[ ! -d "$tmp/Earloop.app" ]]; then
    echo "Update archive ${archive} has no Earloop.app." >&2
    rm -rf "$tmp"
    return 1
  fi
  macos_sign_verify_app "$tmp/Earloop.app" "$bundle_id" || status=$?
  rm -rf "$tmp"
  return "$status"
}
