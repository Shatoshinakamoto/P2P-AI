#!/usr/bin/env bash
# build.sh -- builds the Linux package of the P2P-AI Node (Node Manager + Python node), the Linux counterpart of
# packaging/windows/build.ps1 (docs/features/node-linux-package.md, docs/commands/build-node-linux.md).
#
# Steps (each stops the build on failure, `set -euo pipefail`):
#   1. A fresh virtual environment under build/node-linux/venv gets exactly requirements-build.txt (shared with the
#      Windows build), hash-checked and wheels only.
#   2. The Python node + Node Manager test suite runs.
#   3. PyInstaller freezes p2p-node-manager and p2pnode with the shared recipe (../windows/p2p-node.spec, one-folder
#      build); `p2pnode --version` and smoke_frozen.py (frozen manager + node against a mock gateway on 127.0.0.1)
#      check the frozen programs.
#   4. THIRD-PARTY-NOTICES.txt and a CycloneDX SBOM (collect_notices.py).
#   5. The package folder: the frozen programs, install.sh, the icon, LICENSE, LINKS.txt (PyInstaller's relative
#      library links) and MANIFEST.sha256 (SHA-256 of every file, checked by install.sh before it copies anything).
#   6. A reproducible tar.gz (sorted names, owner 0:0, fixed modes, every date = the commit time) and SHA-256 sums.
#
# Output (the release layout of docs/features/release-process.md):
#   dist/<version>/linux/P2P-AI-Node-linux-<arch>-<version>.tar.gz
#   dist/<version>/sbom/node-linux-<arch>.cdx.json
# `scripts/release.py sign` then writes dist/<version>/SHA256SUMS over everything and signs it with cosign. A
# stand-alone build also gets build/node-linux/SHA256SUMS.txt (outside dist/, so the release sums do not list it twice).
#
# Usage: P2P-AI-Nodes/Python/packaging/linux/build.sh [--version vX.Y.Z] [--python PATH] [--skip-tests]
#
# Security:
# - Runs as a normal user and refuses root: nothing here needs privileges (NIST AC-6).
# - Supply chain: exact versions with SHA-256 hashes, --only-binary :all:, a fresh venv per build, scripts that read
#   build data run with `python -I` (SLSA build integrity, NIST SP 800-161, SSDF PS.2/PW.4, CWE-494, CWE-427).
# - Every tool is called with quoted arguments, never through eval or a string handed to a shell (CWE-78).
# - The build folder is created with umask 077 and only the package files get world-readable modes (CWE-732).
# - --version is allow-list checked before it is used in any path (CWE-22, CWE-20).
# Dependencies: bash, GNU tar, gzip, sha256sum, git (for the commit time), Python 3.11+ with venv.
set -euo pipefail
umask 077

here="$(cd "$(dirname "$0")" && pwd)"
win="$here/../windows"            # shared recipe, requirements, smoke test and notices collector
src="$(cd "$here/../.." && pwd)"  # P2P-AI-Nodes/Python
repo="$(cd "$src/../.." && pwd)"

version="" python="python3" skip_tests=0
die() { printf 'error: %s\n' "$*" >&2; exit 1; }
step() { printf '\n==> %s\n' "$*"; }
while [ $# -gt 0 ]; do
  case "$1" in
    --version) [ $# -ge 2 ] || die "--version needs a value"; version="$2"; shift 2 ;;
    --python) [ $# -ge 2 ] || die "--python needs a value"; python="$2"; shift 2 ;;
    --skip-tests) skip_tests=1; shift ;;
    -h|--help) sed -n '2,32p' "$0"; exit 0 ;;
    *) die "unknown option: $1 (see --help)" ;;
  esac
done
# SECURITY: least privilege; a build as root would also leave root-owned files in the checkout (NIST AC-6).
[ "$(id -u)" -ne 0 ] || die "do not build as root"
[ "$(uname -s)" = Linux ] || die "this script builds the Linux package; use packaging/windows/build.ps1 on Windows"

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) die "unsupported CPU architecture $(uname -m) (amd64 and arm64 are built)" ;;
esac

work="$repo/build/node-linux"
rm -rf "$work"
mkdir -p "$work"

# ---- 1. Build environment ----
step "Build environment"
"$python" -c 'import sys; assert sys.version_info >= (3, 11), "Python 3.11+ required"'
"$python" -m venv "$work/venv"
vpy="$work/venv/bin/python"
# SECURITY: only the hashed files of requirements-build.txt, no source builds (CWE-494).
"$vpy" -m pip install --disable-pip-version-check --no-input \
  --require-hashes --only-binary :all: -r "$win/requirements-build.txt"

app_version="$("$vpy" -I -c 'import sys; sys.path.insert(0, sys.argv[1]); import p2pmanager; print(p2pmanager.VERSION)' "$src")"
[[ "$app_version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "cannot read p2pmanager.VERSION"
[ -n "$version" ] || version="v$app_version"
# SECURITY: the version becomes part of paths and file names, so it is allow-listed first (CWE-22).
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]{1,32})?$ ]] || die "--version must look like v1.2.3 or v1.2.3-rc.1"
numeric="${version#v}"; numeric="${numeric%%-*}"
out="$repo/dist/$version"
mkdir -p "$out/linux" "$out/sbom"
printf 'version %s, architecture %s, output %s\n' "$version" "$arch" "$out"

# ---- 2. Tests ----
if [ "$skip_tests" -eq 1 ]; then
  printf 'WARNING: tests skipped (--skip-tests): do not publish this build\n' >&2
else
  step "Tests"
  # Deterministic: do not probe this machine's GPU during tests.
  (cd "$src" && P2P_NODE_GPU_PROBE=0 "$vpy" -m pytest -q -p no:cacheprovider tests)
fi

# ---- 3. Freeze ----
step "Freeze (PyInstaller)"
# Reproducible output: SOURCE_DATE_EPOCH is the commit time, as the image and archive builds use (release.py), unless
# the caller set one; with it and a fixed PYTHONHASHSEED, PyInstaller writes the same bytes for the same inputs
# (SLSA, NIST CM-2: a rebuild can be compared with the published package).
# No silent fall-back to the current time: that would make every build differ.
sde="${SOURCE_DATE_EPOCH:-$(git -C "$repo" log -1 --format=%ct 2>/dev/null || true)}"
[[ "$sde" =~ ^[0-9]{1,12}$ ]] || die "cannot read the commit time with git: set SOURCE_DATE_EPOCH (seconds since 1970)"
icon="$work/p2p-ai-node.png"
"$vpy" -I -c 'import sys; sys.path.insert(0, sys.argv[1]); from p2pmanager.tray import make_icon_image; make_icon_image("online", 256).save(sys.argv[2])' "$src" "$icon"
# The recipe reads the version from the environment; no icon is embedded in Linux executables.
SOURCE_DATE_EPOCH="$sde" PYTHONHASHSEED=0 P2P_BUILD_VERSION="$numeric" "$vpy" -m PyInstaller --noconfirm --clean \
  --distpath "$work/dist" --workpath "$work/pyi" "$win/p2p-node.spec"
app="$work/dist/P2P-AI-Node"
for e in "$app/p2p-node-manager" "$app/p2pnode"; do [ -x "$e" ] || die "missing build output $e"; done
node_version="$("$app/p2pnode" --version)"
[[ "$node_version" =~ ^p2pnode-python\ [0-9] ]] || die "p2pnode --version failed"
printf 'smoke: %s\n' "$node_version"
if [ "$skip_tests" -eq 0 ]; then
  # End-to-end check of the frozen programs, not the source tree (a module PyInstaller did not collect fails here).
  step "Smoke test (frozen build)"
  "$vpy" -I "$win/smoke_frozen.py" "$app" "$src"
fi

# ---- 4. Notices + SBOM ----
step "Notices and SBOM"
sbom="$out/sbom/node-linux-$arch.cdx.json"
"$vpy" -I "$win/collect_notices.py" --version "${version#v}" --notices "$app/THIRD-PARTY-NOTICES.txt" \
  --sbom "$sbom" --file "$app/p2p-node-manager" --file "$app/p2pnode"

# ---- 5. Package folder ----
step "Package"
name="P2P-AI-Node-linux-$arch-$version"
pkg="$work/pkg/$name"
mkdir -p "$pkg"
cp -a "$app" "$pkg/program"
install -m 0755 "$here/install.sh" "$pkg/install.sh"
install -m 0644 "$icon" "$pkg/p2p-ai-node.png"
install -m 0644 "$repo/LICENSE" "$pkg/LICENSE.txt"
# SECURITY: package files are readable by everyone (they hold no secrets) but writable by the owner only; the umask
# above made the build folder private, so the modes are set explicitly (CWE-732).
find "$pkg" -type d -exec chmod 0755 {} +
find "$pkg" -type f -perm -u+x -exec chmod 0755 {} +
find "$pkg" -type f ! -perm -u+x -exec chmod 0644 {} +
# PyInstaller links some bundled libraries to their copies under _internal/ with relative symbolic links. They are
# listed in LINKS.txt ("<link><TAB><target>"), which install.sh compares with what it finds; every target must be a
# relative path inside the package folder (CWE-59).
(cd "$pkg" && find . -type l -printf '%P\t%l\n' | LC_ALL=C sort) > "$work/LINKS.txt"
while IFS=$'\t' read -r link target; do
  case "/$target/" in */../*|//*) die "link $link points outside its folder ($target)" ;; esac
  [ -f "$pkg/$(dirname "$link")/$target" ] || die "link $link does not point to a packaged file"
done < "$work/LINKS.txt"
install -m 0644 "$work/LINKS.txt" "$pkg/LINKS.txt"
# SECURITY: install.sh checks every file against this list before copying anything (NIST SI-7; a truncated or
# altered unpack is refused instead of half-installed). It is not a signature: the release SHA256SUMS signed with
# cosign is the authenticity control.
(cd "$pkg" && find . -type f ! -name MANIFEST.sha256 -printf '%P\0' | LC_ALL=C sort -z | xargs -0 sha256sum --) > "$work/MANIFEST.sha256"
install -m 0644 "$work/MANIFEST.sha256" "$pkg/MANIFEST.sha256"

# ---- 6. Reproducible archive + sums ----
tgz="$out/linux/$name.tar.gz"
tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$sde" --format=gnu \
  -C "$work/pkg" -cf - "$name" | gzip -n -9 > "$tgz"
chmod 0644 "$tgz" "$sbom"
(cd "$out" && sha256sum "linux/$name.tar.gz" "sbom/node-linux-$arch.cdx.json") > "$work/SHA256SUMS.txt"
cat "$work/SHA256SUMS.txt"
printf '\nbuilt %s\n' "$tgz"
