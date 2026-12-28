#!/bin/sh
# Build a universal (arm64 + x86_64) macOS .pkg installer for KillPort using
# Apple's native lipo, pkgbuild and productbuild tools.
#
# Usage:
#   packaging/macos/build-pkg.sh \
#     --version 1.1.0 \
#     --arm64-bin bin/killport_darwin_arm64 \
#     --amd64-bin bin/killport_darwin_amd64 \
#     --output dist/killport_1.1.0_darwin_universal.pkg

set -eu

VERSION=""
ARM64_BIN=""
AMD64_BIN=""
OUTPUT_PATH=""
REPO_ROOT="."
TMP_DIR=""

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
    --version)
      [ "$#" -ge 2 ] || fail "Missing value for --version"
      VERSION="$2"
      shift 2
      ;;
    --arm64-bin)
      [ "$#" -ge 2 ] || fail "Missing value for --arm64-bin"
      ARM64_BIN="$2"
      shift 2
      ;;
    --amd64-bin)
      [ "$#" -ge 2 ] || fail "Missing value for --amd64-bin"
      AMD64_BIN="$2"
      shift 2
      ;;
    --output)
      [ "$#" -ge 2 ] || fail "Missing value for --output"
      OUTPUT_PATH="$2"
      shift 2
      ;;
    --repo-root)
      [ "$#" -ge 2 ] || fail "Missing value for --repo-root"
      REPO_ROOT="$2"
      shift 2
      ;;
    *)
      fail "Unknown argument: $1"
      ;;
  esac
done

[ -n "$VERSION" ] || fail "--version is required"
[ -n "$ARM64_BIN" ] || fail "--arm64-bin is required"
[ -n "$AMD64_BIN" ] || fail "--amd64-bin is required"
[ -n "$OUTPUT_PATH" ] || fail "--output is required"

if ! printf '%s\n' "$VERSION" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'; then
  fail "Invalid version '$VERSION'. Expected MAJOR.MINOR.PATCH without leading zeros."
fi

[ -f "$ARM64_BIN" ] || fail "arm64 binary not found: $ARM64_BIN"
[ -f "$AMD64_BIN" ] || fail "amd64 binary not found: $AMD64_BIN"
[ -f "${REPO_ROOT}/LICENSE" ] || fail "LICENSE not found under ${REPO_ROOT}"
[ -f "${REPO_ROOT}/README.md" ] || fail "README.md not found under ${REPO_ROOT}"

for tool in lipo pkgbuild productbuild; do
  command -v "$tool" >/dev/null 2>&1 || fail "$tool is required (run on macOS)."
done

TMP_DIR="$(mktemp -d)"
ROOT_DIR="${TMP_DIR}/root"
RESOURCES_DIR="${TMP_DIR}/resources"
COMPONENT_PKG="${TMP_DIR}/killport-component.pkg"
DIST_XML="${TMP_DIR}/distribution.xml"

mkdir -p \
  "${ROOT_DIR}/usr/local/bin" \
  "${ROOT_DIR}/usr/local/share/doc/killport" \
  "${ROOT_DIR}/usr/local/share/killport" \
  "$RESOURCES_DIR"

lipo -create "$ARM64_BIN" "$AMD64_BIN" -output "${ROOT_DIR}/usr/local/bin/killport"
chmod 0755 "${ROOT_DIR}/usr/local/bin/killport"
lipo -info "${ROOT_DIR}/usr/local/bin/killport"

cp "${REPO_ROOT}/LICENSE" "${ROOT_DIR}/usr/local/share/doc/killport/LICENSE"
cp "${REPO_ROOT}/README.md" "${ROOT_DIR}/usr/local/share/doc/killport/README.md"
chmod 0644 \
  "${ROOT_DIR}/usr/local/share/doc/killport/LICENSE" \
  "${ROOT_DIR}/usr/local/share/doc/killport/README.md"

cat <<'EOF' > "${ROOT_DIR}/usr/local/share/killport/uninstall.sh"
#!/bin/sh
set -eu

if [ "$(id -u)" -ne 0 ]; then
  printf 'Run with sudo: sudo /usr/local/share/killport/uninstall.sh\n' >&2
  exit 1
fi

rm -f /usr/local/bin/killport
rm -rf /usr/local/share/doc/killport /usr/local/share/killport
pkgutil --forget io.github.ricrdoss.killport >/dev/null 2>&1 || true
printf 'KillPort has been uninstalled.\n'
EOF
chmod 0755 "${ROOT_DIR}/usr/local/share/killport/uninstall.sh"

pkgbuild \
  --root "$ROOT_DIR" \
  --identifier "io.github.ricrdoss.killport" \
  --version "$VERSION" \
  --ownership recommended \
  --install-location "/" \
  "$COMPONENT_PKG"

cp "${REPO_ROOT}/LICENSE" "${RESOURCES_DIR}/license.txt"

cat <<EOF > "${RESOURCES_DIR}/welcome.html"
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <style>
    body { font-family: -apple-system, BlinkMacSystemFont, sans-serif; font-size: 13px; line-height: 1.5; }
    code { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
  </style>
</head>
<body>
  <h2>KillPort ${VERSION}</h2>
  <p>Find the process using a TCP port, inspect its project and Git branch, and stop it from your terminal.</p>
  <p>This installer places the universal (Apple Silicon &amp; Intel) <code>killport</code> executable in <code>/usr/local/bin/killport</code> and documentation in <code>/usr/local/share/doc/killport</code>.</p>
</body>
</html>
EOF

cat <<EOF > "${RESOURCES_DIR}/conclusion.html"
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <style>
    body { font-family: -apple-system, BlinkMacSystemFont, sans-serif; font-size: 13px; line-height: 1.5; }
    code { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
  </style>
</head>
<body>
  <h2>KillPort ${VERSION} is installed</h2>
  <p>Open Terminal and run <code>killport</code> for the interactive view, or <code>killport --help</code> for CLI commands.</p>
  <p>To verify the version, run <code>killport version</code>.</p>
  <p>To uninstall later, run:<br><code>sudo /usr/local/share/killport/uninstall.sh</code></p>
</body>
</html>
EOF

cat <<EOF > "$DIST_XML"
<?xml version="1.0" encoding="utf-8"?>
<installer-gui-script minSpecVersion="2">
    <title>KillPort ${VERSION}</title>
    <options customize="never" require-scripts="false" hostArchitectures="arm64,x86_64"/>
    <domains enable_localSystem="true"/>
    <welcome file="welcome.html" mime-type="text/html"/>
    <license file="license.txt" mime-type="text/plain"/>
    <conclusion file="conclusion.html" mime-type="text/html"/>
    <choices-outline>
        <line choice="io.github.ricrdoss.killport"/>
    </choices-outline>
    <choice id="io.github.ricrdoss.killport" visible="false">
        <pkg-ref id="io.github.ricrdoss.killport"/>
    </choice>
    <pkg-ref id="io.github.ricrdoss.killport" version="${VERSION}" onConclusion="none">killport-component.pkg</pkg-ref>
</installer-gui-script>
EOF

mkdir -p "$(dirname "$OUTPUT_PATH")"
productbuild \
  --distribution "$DIST_XML" \
  --package-path "$TMP_DIR" \
  --resources "$RESOURCES_DIR" \
  "$OUTPUT_PATH"

printf 'Built macOS installer: %s\n' "$OUTPUT_PATH"
