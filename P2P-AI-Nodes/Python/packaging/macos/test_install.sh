#!/bin/bash
# test_install.sh -- checks packaging/macos/install.sh: install, update, sign-in entry, tamper refusals, hostile HOME,
# links that leave the package, uninstall (docs/features/node-macos-package.md, "Test evidence").
#
# Usage:
#   test_install.sh <P2P-AI-Node-macos-arm64-<version>.zip>   on a Mac, with a package made by build.sh
#   test_install.sh                                            anywhere: makes a stand-in package with the same
#                                                              layout (fake programs, relative links incl. ../);
#                                                              off macOS, launchctl, open and ditto are replaced by
#                                                              logging stand-ins on PATH
# Run as a normal user. Prints PASS/FAIL per check; exit code 0 only when all pass.
#
# Security: a fresh mktemp folder is used as HOME, so the real ~/Applications, LaunchAgents and data are never
# touched, and it is removed at the end. Stand-ins only log their arguments.
set -uo pipefail
[ "$(id -u)" -ne 0 ] || { echo "run as a normal user" >&2; exit 2; }
here="$(cd "$(dirname "$0")" && pwd)"
fail=0; ok() { echo "PASS $1"; }; bad() { echo "FAIL $1"; fail=1; }
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
export HOME="$T/home"; mkdir -p "$HOME"

if [ "$(uname -s)" != Darwin ]; then
  mkdir "$T/shim"
  for c in launchctl open; do printf '#!/bin/sh\necho "%s $*" >> "%s/calls.log"\n' "$c" "$T" > "$T/shim/$c"; done
  # ditto SRC DST copies SRC to DST keeping links (cp -a does the same for this use).
  printf '#!/bin/sh\nexec cp -a "$1" "$2"\n' > "$T/shim/ditto"
  chmod 755 "$T/shim/"*; export PATH="$T/shim:$PATH"
fi

if [ $# -ge 1 ]; then
  mkdir "$T/u" && ditto -x -k "$1" "$T/u"; P=$(ls -d "$T"/u/*/)
  P="${P%/}"
else
  P="$T/u/P2P-AI-Node-macos-arm64-v0.0.0-test"; A="$P/P2P-AI-Node.app/Contents"
  mkdir -p "$A/MacOS" "$A/Frameworks/lib" "$A/Resources"
  for p in p2p-node-manager p2pnode; do printf '#!/bin/sh\necho "p2pnode-python 0.0.0"\nsleep 30\n' > "$A/MacOS/$p"; chmod 755 "$A/MacOS/$p"; done
  echo data > "$A/Frameworks/lib/libx.dylib"; echo plist > "$A/Info.plist"
  ln -s ../Frameworks/lib/libx.dylib "$A/Resources/libx.dylib"     # PyInstaller-style cross link
  ln -s lib/libx.dylib "$A/Frameworks/libx.dylib"
  cp "$here/install.sh" "$P/install.sh"; chmod 755 "$P/install.sh"; echo lic > "$P/LICENSE.txt"
  (cd "$P" && find . -type l | sed 's#^\./##' | LC_ALL=C sort | while IFS= read -r l; do printf '%s\t%s\n' "$l" "$(readlink "$l")"; done) > "$P/LINKS.txt"
  (cd "$P" && find . -type f ! -name MANIFEST.sha256 | sed 's#^\./##' | LC_ALL=C sort | while IFS= read -r f; do shasum -a 256 -- "$f"; done) > "$P/MANIFEST.sha256"
fi
ok "package at $(basename "$P")"
APP="$HOME/Applications/P2P-AI-Node.app"; DATA="$HOME/Library/Application Support/P2P-AI-Node"
PL="$HOME/Library/LaunchAgents/org.p2p-ai.node.plist"

"$P/install.sh" --no-launch --autostart > "$T/o1" 2>&1 && ok "install" || { bad "install"; cat "$T/o1"; }
[ -x "$APP/Contents/MacOS/p2pnode" ] && ok "app installed" || bad "app"
[ -L "$APP/Contents/Resources/libx.dylib" ] || [ $# -ge 1 ] && ok "links kept" || bad "links"
[ "$(stat -c %a "$DATA" 2>/dev/null || stat -f %Lp "$DATA")" = 700 ] && ok "data folder 0700" || bad "data mode"
grep -q "<string>$APP/Contents/MacOS/p2p-node-manager</string>" "$PL" && grep -q "<string>--start-node</string>" "$PL" && ok "LaunchAgent written" || bad "plist"
if command -v plutil >/dev/null; then plutil -lint "$PL" >/dev/null && ok "plutil -lint" || bad "plutil"; else python3 -c 'import plistlib,sys; d=plistlib.load(open(sys.argv[1],"rb")); assert d["Label"]=="org.p2p-ai.node" and d["RunAtLoad"] is True' "$PL" && ok "plist parses (plistlib)" || bad "plist parse"; fi
[ ! -f "$T/calls.log" ] || grep -q "launchctl bootstrap gui/$(id -u) $PL" "$T/calls.log" && ok "LaunchAgent loaded" || bad "bootstrap"
echo '{"name":"keep"}' > "$DATA/node.json"
"$P/install.sh" > "$T/o2" 2>&1 && ok "update" || { bad "update"; cat "$T/o2"; }
[ ! -e "$PL" ] && ok "update without --autostart removes the LaunchAgent" || bad "plist kept"
grep -q keep "$DATA/node.json" && ok "update keeps data" || bad "data lost"
[ ! -f "$T/calls.log" ] || grep -q "^open $APP$" "$T/calls.log" && ok "launch opens the app" || bad "open"
[ ! -e "$HOME/Applications/.P2P-AI-Node.app.new" ] && [ ! -e "$HOME/Applications/.P2P-AI-Node.app.old" ] && ok "no leftovers" || bad "leftovers"
t() { rm -rf "$T/t"; cp -a "$P" "$T/t"; }
t; echo x >> "$T/t/P2P-AI-Node.app/Contents/MacOS/p2pnode"; "$T/t/install.sh" --no-launch > "$T/o" 2>&1 && bad "changed file accepted" || { grep -q "do not match" "$T/o" && ok "changed file refused" || { bad "changed msg"; cat "$T/o"; }; }
t; echo x > "$T/t/P2P-AI-Node.app/Contents/MacOS/libevil.dylib"; "$T/t/install.sh" --no-launch > "$T/o" 2>&1 && bad "extra file accepted" || { grep -q "not in MANIFEST" "$T/o" && ok "extra file refused" || bad "extra msg"; }
t; ln -s /etc/passwd "$T/t/P2P-AI-Node.app/Contents/Resources/evil"; "$T/t/install.sh" --no-launch > "$T/o" 2>&1 && bad "planted link accepted" || { grep -q "not in LINKS" "$T/o" && ok "planted link refused" || bad "link msg"; }
t; rm "$T/t/MANIFEST.sha256"; "$T/t/install.sh" --no-launch > /dev/null 2>&1 && bad "no manifest accepted" || ok "missing manifest refused"
if [ $# -eq 0 ]; then
  # A listed link that leaves the package: rebuild LINKS.txt and MANIFEST.sha256 so only the escape check can catch it.
  t; ln -s ../../../../../etc/hosts "$T/t/P2P-AI-Node.app/Contents/Resources/up"
  (cd "$T/t" && find . -type l | sed 's#^\./##' | LC_ALL=C sort | while IFS= read -r l; do printf '%s\t%s\n' "$l" "$(readlink "$l")"; done) > "$T/t/LINKS.txt"
  (cd "$T/t" && find . -type f ! -name MANIFEST.sha256 | sed 's#^\./##' | LC_ALL=C sort | while IFS= read -r f; do shasum -a 256 -- "$f"; done) > "$T/t/MANIFEST.sha256"
  "$T/t/install.sh" --no-launch > "$T/o" 2>&1 && bad "escaping link accepted" || { grep -q "leaves the package" "$T/o" && ok "escaping link refused" || { bad "escape msg"; cat "$T/o"; }; }
  t; ln -s /etc/hosts "$T/t/P2P-AI-Node.app/Contents/Resources/abs"
  (cd "$T/t" && find . -type l | sed 's#^\./##' | LC_ALL=C sort | while IFS= read -r l; do printf '%s\t%s\n' "$l" "$(readlink "$l")"; done) > "$T/t/LINKS.txt"
  (cd "$T/t" && find . -type f ! -name MANIFEST.sha256 | sed 's#^\./##' | LC_ALL=C sort | while IFS= read -r f; do shasum -a 256 -- "$f"; done) > "$T/t/MANIFEST.sha256"
  "$T/t/install.sh" --no-launch > "$T/o" 2>&1 && bad "absolute link accepted" || { grep -q "leaves the package" "$T/o" && ok "absolute link refused" || bad "abs msg"; }
fi
HOME='/tmp/a&b' "$P/install.sh" --no-launch > /dev/null 2>&1 && bad "& in HOME accepted" || ok "& in HOME refused"
HOME='/tmp/a<b' "$P/install.sh" --no-launch > /dev/null 2>&1 && bad "< in HOME accepted" || ok "< in HOME refused"
HOME='rel' "$P/install.sh" --no-launch > /dev/null 2>&1 && bad "relative HOME accepted" || ok "relative HOME refused"
"$P/install.sh" --uninstall > "$T/o9" 2>&1 && ok "uninstall" || bad "uninstall"
[ ! -e "$APP" ] && [ ! -e "$PL" ] && ok "app and LaunchAgent removed" || bad "remove"
grep -q keep "$DATA/node.json" && grep -q "kept your node data" "$T/o9" && ok "uninstall keeps data and says where" || bad "data after uninstall"
[ $fail -eq 0 ] && echo "ALL PASS" || { echo FAILED; exit 1; }
