#!/bin/bash
# build.sh -- builds the macOS package of the P2P-AI Node (Node Manager + Python node as P2P-AI-Node.app), the macOS
# counterpart of packaging/windows/build.ps1 and packaging/linux/build.sh (docs/features/node-macos-package.md,
# docs/commands/build-node-macos.md). UNTESTED ON A MAC so far: see "Limitations" in the feature page.
#
# Steps (each stops the build on failure, `set -euo pipefail`):
#   1. A fresh virtual environment under build/node-macos/venv gets exactly requirements-build.txt (shared with the
#      other builds; its darwin-only entries add macholib and pyobjc for the menu-bar icon), hash-checked, wheels only.
#   2. The Python node + Node Manager test suite runs.
#   3. PyInstaller builds P2P-AI-Node.app with the shared recipe (../windows/p2p-node.spec); `p2pnode --version` and
#      smoke_frozen.py (frozen manager + node against a mock gateway on 127.0.0.1) check the programs inside it.
#   4. Code signing: with P2P_MACOS_SIGN_IDENTITY (a "Developer ID Application" certificate in the keychain) every
#      program and library is re-signed with the hardened runtime and a secure timestamp; otherwise the app keeps
#      PyInstaller's ad-hoc signature and the script warns. `codesign --verify --deep --strict` checks the result.
#   5. Notarisation (only with a Developer ID and P2P_MACOS_NOTARY_PROFILE, a notarytool keychain profile): the app is
#      sent to Apple's notary service, and the ticket is stapled to the app.
#   6. Notices and a CycloneDX SBOM (collect_notices.py).
#   7. The package folder: P2P-AI-Node.app, install.sh, LICENSE, LINKS.txt (the bundle's relative links) and
#      MANIFEST.sha256 (SHA-256 of every file, checked by install.sh), zipped with ditto, plus SHA-256 sums.
#
# Output (release layout of docs/features/release-process.md):
#   dist/<version>/macos/P2P-AI-Node-macos-arm64-<version>.zip
#   dist/<version>/sbom/node-macos-arm64.cdx.json
#
# Usage: P2P-AI-Nodes/Python/packaging/macos/build.sh [--version vX.Y.Z] [--python PATH] [--skip-tests]
#
# Security:
# - Runs as a normal user and refuses root (NIST AC-6).
# - Supply chain: exact versions with SHA-256 hashes, --only-binary :all:, a fresh venv, `python -I` for scripts that
#   read build data (SLSA, NIST SP 800-161, SSDF PS.2/PW.4, CWE-494, CWE-427).
# - Signing secrets never appear here: the certificate is chosen by name from the keychain and the notary
#   credentials by keychain profile name, so no key, password or API key is on the command line (CWE-798, CWE-214).
# - Hardened runtime on a Developer ID build; no entitlements are added (no JIT, no library-validation exception).
# - --version and the environment values are allow-list checked before use (CWE-20, CWE-22, CWE-78).
# - Written for the bash 3.2 that macOS ships (no bash 4 features).
# Dependencies: macOS 11+ on Apple Silicon, Xcode command line tools (codesign, xcrun notarytool/stapler), ditto,
# shasum, Python 3.11+ (python.org or Homebrew) with venv.
set -euo pipefail
umask 077

here="$(cd "$(dirname "$0")" && pwd)"
win="$here/../windows"
src="$(cd "$here/../.." && pwd)"
repo="$(cd "$src/../.." && pwd)"

version="" python="python3" skip_tests=0
die() { printf 'error: %s\n' "$*" >&2; exit 1; }
step() { printf '\n==> %s\n' "$*"; }
while [ $# -gt 0 ]; do
  case "$1" in
    --version) [ $# -ge 2 ] || die "--version needs a value"; version="$2"; shift 2 ;;
    --python) [ $# -ge 2 ] || die "--python needs a value"; python="$2"; shift 2 ;;
    --skip-tests) skip_tests=1; shift ;;
    -h|--help) sed -n '2,38p' "$0"; exit 0 ;;
    *) die "unknown option: $1 (see --help)" ;;
  esac
done
[ "$(id -u)" -ne 0 ] || die "do not build as root"
[ "$(uname -s)" = Darwin ] || die "this script builds the macOS package and must run on macOS"
# Apple Silicon only: cryptography 50 publishes no Intel macOS wheel, and --only-binary forbids a source build.
[ "$(uname -m)" = arm64 ] || die "the macOS package is built on Apple Silicon (arm64) only"
arch=arm64

identity="${P2P_MACOS_SIGN_IDENTITY:-}"
notary="${P2P_MACOS_NOTARY_PROFILE:-}"
# SECURITY: these names reach codesign/notarytool as single arguments; still, only plain printable names are taken.
case "$identity" in *[!A-Za-z0-9\ .,:\(\)_-]*) die "P2P_MACOS_SIGN_IDENTITY holds unexpected characters" ;; esac
case "$notary" in *[!A-Za-z0-9._-]*) die "P2P_MACOS_NOTARY_PROFILE holds unexpected characters" ;; esac
[ -z "$notary" ] || [ -n "$identity" ] || die "notarisation needs a Developer ID (P2P_MACOS_SIGN_IDENTITY)"

work="$repo/build/node-macos"
rm -rf "$work"
mkdir -p "$work"

# ---- 1. Build environment ----
step "Build environment"
"$python" -c 'import sys; assert sys.version_info >= (3, 11), "Python 3.11+ required"'
"$python" -m venv "$work/venv"
vpy="$work/venv/bin/python"
"$vpy" -m pip install --disable-pip-version-check --no-input \
  --require-hashes --only-binary :all: -r "$win/requirements-build.txt"

app_version="$("$vpy" -I -c 'import sys; sys.path.insert(0, sys.argv[1]); import p2pmanager; print(p2pmanager.VERSION)' "$src")"
printf '%s' "$app_version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || die "cannot read p2pmanager.VERSION"
[ -n "$version" ] || version="v$app_version"
# SECURITY: allow-listed before it becomes part of paths (CWE-22).
printf '%s' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]{1,32})?$' || die "--version must look like v1.2.3 or v1.2.3-rc.1"
numeric="${version#v}"; numeric="${numeric%%-*}"
out="$repo/dist/$version"
mkdir -p "$out/macos" "$out/sbom"
printf 'version %s, output %s\n' "$version" "$out"

# ---- 2. Tests ----
if [ "$skip_tests" -eq 1 ]; then
  printf 'WARNING: tests skipped (--skip-tests): do not publish this build\n' >&2
else
  step "Tests"
  (cd "$src" && P2P_NODE_GPU_PROBE=0 "$vpy" -m pytest -q -p no:cacheprovider tests)
fi

# ---- 3. Freeze ----
step "Freeze (PyInstaller)"
icon="$work/p2p-ai-node.png"
"$vpy" -I -c 'import sys; sys.path.insert(0, sys.argv[1]); from p2pmanager.tray import make_icon_image; make_icon_image("online", 1024).save(sys.argv[2])' "$src" "$icon"
sde="${SOURCE_DATE_EPOCH:-$(git -C "$repo" log -1 --format=%ct 2>/dev/null || true)}"
printf '%s' "$sde" | grep -Eq '^[0-9]{1,12}$' || die "cannot read the commit time with git: set SOURCE_DATE_EPOCH"
# PyInstaller turns the PNG into the app's .icns icon (with Pillow, which the build set has).
SOURCE_DATE_EPOCH="$sde" PYTHONHASHSEED=0 P2P_BUILD_VERSION="$numeric" P2P_BUILD_ICON="$icon" \
  "$vpy" -m PyInstaller --noconfirm --clean --distpath "$work/dist" --workpath "$work/pyi" "$win/p2p-node.spec"
app="$work/dist/P2P-AI-Node.app"
bin="$app/Contents/MacOS"
for e in "$bin/p2p-node-manager" "$bin/p2pnode"; do [ -x "$e" ] || die "missing build output $e"; done
node_version="$("$bin/p2pnode" --version)"
case "$node_version" in "p2pnode-python "[0-9]*) ;; *) die "p2pnode --version failed" ;; esac
printf 'smoke: %s\n' "$node_version"
if [ "$skip_tests" -eq 0 ]; then
  step "Smoke test (frozen build)"
  "$vpy" -I "$win/smoke_frozen.py" "$bin" "$src"
fi

# ---- 4. Signing ----
if [ -n "$identity" ]; then
  step "Sign (Developer ID, hardened runtime)"
  # Inside out: every Mach-O file first, then the app itself. SECURITY: --options runtime (hardened runtime) and a
  # secure timestamp, which notarisation requires; no entitlements file.
  find "$app/Contents" -type f \( -perm -u+x -o -name '*.so' -o -name '*.dylib' \) -print0 |
    while IFS= read -r -d '' f; do
      if file -b "$f" | grep -q 'Mach-O'; then
        codesign --force --options runtime --timestamp --sign "$identity" "$f"
      fi
    done
  codesign --force --options runtime --timestamp --sign "$identity" "$app"
else
  printf 'WARNING: no P2P_MACOS_SIGN_IDENTITY: ad-hoc signature only; Gatekeeper will block the app until the user allows it\n' >&2
fi
codesign --verify --deep --strict --verbose=2 "$app"

# ---- 5. Notarisation ----
if [ -n "$notary" ]; then
  step "Notarise"
  ditto -c -k --keepParent "$app" "$work/notarize.zip"
  xcrun notarytool submit "$work/notarize.zip" --keychain-profile "$notary" --wait
  xcrun stapler staple "$app"
  xcrun stapler validate "$app"
  spctl --assess --type execute --verbose=2 "$app"
fi

# ---- 6. Notices + SBOM ----
step "Notices and SBOM"
sbom="$out/sbom/node-macos-$arch.cdx.json"
"$vpy" -I "$win/collect_notices.py" --version "${version#v}" --notices "$work/THIRD-PARTY-NOTICES.txt" \
  --sbom "$sbom" --file "$bin/p2p-node-manager" --file "$bin/p2pnode"

# ---- 7. Package ----
step "Package"
name="P2P-AI-Node-macos-$arch-$version"
pkg="$work/pkg/$name"
mkdir -p "$pkg"
# ditto keeps the bundle's links, extended attributes and the code signature intact.
ditto "$app" "$pkg/P2P-AI-Node.app"
install -m 0755 "$here/install.sh" "$pkg/install.sh"
install -m 0644 "$repo/LICENSE" "$pkg/LICENSE.txt"
install -m 0644 "$work/THIRD-PARTY-NOTICES.txt" "$pkg/THIRD-PARTY-NOTICES.txt"
chmod -R go-w,a+rX "$pkg"
# Relative links inside the bundle (Python.framework and PyInstaller's Resources/Frameworks cross links), listed
# as "<link><TAB><target>"; install.sh accepts exactly these (CWE-59).
(cd "$pkg" && find . -type l | sed 's#^\./##' | LC_ALL=C sort | while IFS= read -r l; do
  printf '%s\t%s\n' "$l" "$(readlink "$l")"; done) > "$work/LINKS.txt"
install -m 0644 "$work/LINKS.txt" "$pkg/LINKS.txt"
# SECURITY: install.sh checks every file against this list first (NIST SI-7). Not a signature: the release
# SHA256SUMS (cosign) and, when present, the Developer ID signature are the authenticity controls.
(cd "$pkg" && find . -type f ! -name MANIFEST.sha256 | sed 's#^\./##' | LC_ALL=C sort | while IFS= read -r f; do
  shasum -a 256 -- "$f"; done) > "$work/MANIFEST.sha256"
install -m 0644 "$work/MANIFEST.sha256" "$pkg/MANIFEST.sha256"
zip="$out/macos/$name.zip"
rm -f "$zip"
(cd "$work/pkg" && ditto -c -k --keepParent "$name" "$zip")
chmod 0644 "$zip" "$sbom"
(cd "$out" && shasum -a 256 "macos/$name.zip" "sbom/node-macos-$arch.cdx.json") > "$work/SHA256SUMS.txt"
cat "$work/SHA256SUMS.txt"
printf '\nbuilt %s\n' "$zip"
