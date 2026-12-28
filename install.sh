#!/bin/sh
# Install KillPort on Linux or macOS from GitHub Releases with SHA-256 verification.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/Ricrdoss/KillPort/main/install.sh | sh
#
# Optional environment variables or flags:
#   KILLPORT_VERSION / --version v1.1.0   Install a specific release tag (default: latest)
#   KILLPORT_INSTALL_DIR / --dir PATH     Install directory (default: "$HOME/.local/bin")

set -eu

REPO="Ricrdoss/KillPort"
USER_AGENT="killport-installer"
TAG_REGEX='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'

REQUESTED_VERSION="${KILLPORT_VERSION:-}"
INSTALL_DIR="${KILLPORT_INSTALL_DIR:-}"
TMP_DIR=""

usage() {
  cat <<'EOF'
Install KillPort from GitHub Releases.

Usage:
  install.sh [--version vX.Y.Z] [--dir PATH]

Options:
  -v, --version VERSION  Release version to install (default: latest)
  -d, --dir PATH         Installation directory (default: "$HOME/.local/bin")
  -h, --help             Show this help message

Environment variables:
  KILLPORT_VERSION       Same as --version
  KILLPORT_INSTALL_DIR   Same as --dir
EOF
}

fail() {
  printf 'Error: %s\n' "$1" >&2
  exit 1
}

cleanup() {
  if [ -n "$TMP_DIR" ] && [ -d "$TMP_DIR" ]; then
    rm -rf "$TMP_DIR"
  fi
}

trap cleanup EXIT INT TERM

while [ "$#" -gt 0 ]; do
  case "$1" in
    -v|--version)
      [ "$#" -ge 2 ] || fail "Missing value for $1"
      REQUESTED_VERSION="$2"
      shift 2
      ;;
    -d|--dir)
      [ "$#" -ge 2 ] || fail "Missing value for $1"
      INSTALL_DIR="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      fail "Unknown argument: $1 (use --help for usage)"
      ;;
  esac
done

if [ -z "$INSTALL_DIR" ]; then
  [ -n "${HOME:-}" ] || fail "HOME is not set. Specify --dir or KILLPORT_INSTALL_DIR."
  INSTALL_DIR="$HOME/.local/bin"
fi

case "$(uname -s)" in
  Linux)  OS="linux" ;;
  Darwin) OS="darwin" ;;
  *)      fail "Unsupported operating system: $(uname -s). Use install.ps1 or the Windows installer on Windows." ;;
esac

case "$(uname -m)" in
  x86_64|amd64)   ARCH="amd64" ;;
  aarch64|arm64)  ARCH="arm64" ;;
  *)              fail "Unsupported CPU architecture: $(uname -m). Supported architectures: amd64, arm64." ;;
esac

command -v tar >/dev/null 2>&1 || fail "tar is required to extract the release archive."

if command -v curl >/dev/null 2>&1; then
  HTTP_CLIENT="curl"
elif command -v wget >/dev/null 2>&1; then
  HTTP_CLIENT="wget"
else
  fail "Either curl or wget is required to download KillPort."
fi

download_file() {
  kp_url="$1"
  kp_dest="$2"
  if [ "$HTTP_CLIENT" = "curl" ]; then
    curl -fsSL -A "$USER_AGENT" -o "$kp_dest" "$kp_url"
  else
    wget -q -U "$USER_AGENT" -O "$kp_dest" "$kp_url"
  fi
}

resolve_latest_tag() {
  kp_resolved=""

  if [ "$HTTP_CLIENT" = "curl" ]; then
    kp_final_url="$(curl -fsSL -A "$USER_AGENT" -o /dev/null -w '%{url_effective}' "https://github.com/${REPO}/releases/latest" 2>/dev/null || true)"
    case "$kp_final_url" in
      */releases/tag/*)
        kp_resolved="${kp_final_url##*/releases/tag/}"
        kp_resolved="${kp_resolved%%\?*}"
        kp_resolved="${kp_resolved%%#*}"
        ;;
    esac
  fi

  if [ -z "$kp_resolved" ]; then
    if [ "$HTTP_CLIENT" = "curl" ]; then
      kp_json="$(curl -fsSL -A "$USER_AGENT" "https://api.github.com/repos/${REPO}/releases/latest")"
    else
      kp_json="$(wget -q -U "$USER_AGENT" -O - "https://api.github.com/repos/${REPO}/releases/latest")"
    fi
    kp_resolved="$(printf '%s\n' "$kp_json" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
  fi

  printf '%s' "$kp_resolved"
}

compute_sha256() {
  kp_file="$1"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$kp_file" | awk '{ print $1 }'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$kp_file" | awk '{ print $1 }'
  elif command -v openssl >/dev/null 2>&1; then
    openssl dgst -sha256 "$kp_file" | awk '{ print $NF }'
  else
    fail "A SHA-256 tool (sha256sum, shasum, or openssl) is required to verify the download."
  fi
}

if [ -n "$REQUESTED_VERSION" ]; then
  case "$REQUESTED_VERSION" in
    v*) TAG="$REQUESTED_VERSION" ;;
    *)  TAG="v$REQUESTED_VERSION" ;;
  esac
else
  TAG="$(resolve_latest_tag)"
fi

if ! printf '%s\n' "$TAG" | grep -Eq "$TAG_REGEX"; then
  fail "Invalid release tag '${TAG:-<empty>}'. Expected vMAJOR.MINOR.PATCH (for example v1.1.0)."
fi

VERSION="${TAG#v}"
ARCHIVE_NAME="killport_${VERSION}_${OS}_${ARCH}.tar.gz"
BASE_URL="https://github.com/${REPO}/releases/download/${TAG}"

TMP_DIR="$(mktemp -d)"
ARCHIVE_PATH="${TMP_DIR}/${ARCHIVE_NAME}"
CHECKSUMS_PATH="${TMP_DIR}/checksums.txt"
EXTRACT_DIR="${TMP_DIR}/extract"
mkdir -p "$EXTRACT_DIR"

printf 'Downloading KillPort %s (%s)...\n' "$TAG" "$ARCHIVE_NAME"
download_file "${BASE_URL}/${ARCHIVE_NAME}" "$ARCHIVE_PATH"
download_file "${BASE_URL}/checksums.txt" "$CHECKSUMS_PATH"

EXPECTED_HASH="$(awk -v target="$ARCHIVE_NAME" '
  {
    name = $2
    sub(/^\*/, "", name)
    sub(/\r$/, "", name)
    if (name == target) {
      print tolower($1)
      exit
    }
  }
' "$CHECKSUMS_PATH")"

[ -n "$EXPECTED_HASH" ] || fail "Could not find a SHA-256 entry for '${ARCHIVE_NAME}' in checksums.txt."
if ! printf '%s\n' "$EXPECTED_HASH" | grep -Eq '^[0-9a-f]{64}$'; then
  fail "Invalid SHA-256 entry for '${ARCHIVE_NAME}' in checksums.txt."
fi

ACTUAL_HASH="$(compute_sha256 "$ARCHIVE_PATH" | tr '[:upper:]' '[:lower:]')"
if [ "$ACTUAL_HASH" != "$EXPECTED_HASH" ]; then
  fail "SHA-256 verification failed for ${ARCHIVE_NAME} (expected ${EXPECTED_HASH}, got ${ACTUAL_HASH})."
fi
printf 'Verified SHA-256 checksum.\n'

tar -xzf "$ARCHIVE_PATH" -C "$EXTRACT_DIR"
[ -f "${EXTRACT_DIR}/killport" ] || fail "Archive '${ARCHIVE_NAME}' did not contain the killport executable."

mkdir -p "$INSTALL_DIR"
STAGE_BIN="${INSTALL_DIR}/.killport.tmp.$$"
cp "${EXTRACT_DIR}/killport" "$STAGE_BIN"
chmod 0755 "$STAGE_BIN"
mv -f "$STAGE_BIN" "${INSTALL_DIR}/killport"

printf '\nInstalled KillPort %s to %s/killport\n' "$TAG" "$INSTALL_DIR"
"${INSTALL_DIR}/killport" version

case ":${PATH:-}:" in
  *":${INSTALL_DIR}:"*)
    printf "\nRun 'killport' to open the interactive view, or 'killport --help' for CLI options.\n"
    ;;
  *)
    printf '\n%s is not currently in your PATH.\n' "$INSTALL_DIR"
    printf 'Add it to your shell profile, for example:\n'
    printf '  export PATH="%s:$PATH"\n' "$INSTALL_DIR"
    ;;
esac
