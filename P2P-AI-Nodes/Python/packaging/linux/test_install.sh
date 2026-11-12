#!/bin/bash
# test_install.sh -- checks install.sh from a built Linux package: install, update, tamper refusals, hostile paths,
# launch and uninstall (docs/features/node-linux-package.md, section 6 and "Verification" in docs/SECURITY-LOG.md).
#
# Usage: P2P-AI-Nodes/Python/packaging/linux/test_install.sh dist/<version>/linux/P2P-AI-Node-linux-<arch>-<version>.tar.gz
# Run as a normal user (install.sh refuses root). Prints PASS/FAIL per check; exit code 0 only when all pass.
#
# Security: everything happens in a fresh mktemp folder used as HOME, so the real home, menu and sign-in entries of
# the user running the test are never touched; the folder is removed at the end. The only process signalled is the
# manager this test started from that folder (matched by its full path and the user's uid).
# Dependencies: bash, coreutils, tar, gzip, procps (pgrep/pkill).
set -uo pipefail
[ $# -eq 1 ] && [ -f "$1" ] || { echo "usage: $0 <package .tar.gz>" >&2; exit 2; }
[ "$(id -u)" -ne 0 ] || { echo "run as a normal user" >&2; exit 2; }
tgz="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
fail=0; ok() { echo "PASS $1"; }; bad() { echo "FAIL $1"; fail=1; }
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
export HOME=$T/home; unset XDG_DATA_HOME XDG_CONFIG_HOME; mkdir -p "$HOME"
mkdir "$T/u" && tar -C "$T/u" -xzf "$tgz"; P=$(ls -d "$T"/u/*)
ok "unpacked $(basename "$P")"
$P/install.sh --no-launch --autostart > $T/o1 2>&1 && ok "install" || { bad "install"; cat $T/o1; }
B=$HOME/.local/share/p2p-ai-node
[ -x $B/program/p2pnode ] && ok "program installed" || bad "program"
[ "$(stat -c %a $B/data)" = 700 ] && ok "data folder 0700" || bad "data mode $(stat -c %a $B/data)"
[ -L $HOME/.local/bin/p2p-node-manager ] && [ "$(readlink $HOME/.local/bin/p2p-node-manager)" = "$B/program/p2p-node-manager" ] && ok "command link" || bad "command link"
grep -q "^Exec=\"$B/program/p2p-node-manager\" --config \"$B/data/node.json\" --tray$" $HOME/.local/share/applications/p2p-ai-node.desktop && ok "menu entry Exec" || bad "menu entry"
grep -q -- "--tray --start-node --no-browser$" $HOME/.config/autostart/p2p-ai-node.desktop && ok "autostart entry" || bad "autostart"
command -v desktop-file-validate >/dev/null && { desktop-file-validate $HOME/.local/share/applications/p2p-ai-node.desktop && ok "desktop-file-validate" || bad "desktop-file-validate"; }
"$B/program/p2pnode" --version | grep -q "^p2pnode-python" && ok "installed node runs" || bad "installed node runs"
echo '{"name":"keep"}' > $B/data/node.json
$P/install.sh --no-launch > $T/o2 2>&1 && ok "update" || { bad "update"; cat $T/o2; }
[ ! -e $HOME/.config/autostart/p2p-ai-node.desktop ] && ok "update without --autostart removes sign-in entry" || bad "autostart kept"
grep -q keep $B/data/node.json && ok "update keeps data" || bad "update lost data"
[ ! -e $B/program.new ] && [ ! -e $B/program.old ] && ok "no leftover program.new/old" || bad "leftovers"
# tamper: a changed file
cp -r $P $T/t1; echo x >> $T/t1/program/p2pnode
$T/t1/install.sh --no-launch > $T/o3 2>&1 && bad "changed file accepted" || { grep -q "do not match" $T/o3 && ok "changed file refused"; }
# tamper: an extra file
cp -r $P $T/t2; echo x > $T/t2/program/libevil.so
$T/t2/install.sh --no-launch > $T/o4 2>&1 && bad "extra file accepted" || { grep -q "not in MANIFEST" $T/o4 && ok "extra file refused" || { bad "extra msg"; cat $T/o4; }; }
# tamper: missing manifest
cp -r $P $T/t3; rm $T/t3/MANIFEST.sha256
$T/t3/install.sh --no-launch > $T/o5 2>&1 && bad "no manifest accepted" || ok "missing manifest refused"
# symlink planted
cp -r $P $T/t5; ln -s /etc/passwd $T/t5/program/link
$T/t5/install.sh --no-launch > $T/o7 2>&1 && bad "symlink accepted" || ok "symlink refused"
# hostile XDG_DATA_HOME
XDG_DATA_HOME='/tmp/a"b' $P/install.sh --no-launch > $T/o6 2>&1 && bad "quote in XDG_DATA_HOME accepted" || ok "quote in XDG_DATA_HOME refused"
XDG_DATA_HOME='/tmp/a%fb' $P/install.sh --no-launch > /dev/null 2>&1 && bad "% accepted" || ok "% in XDG_DATA_HOME refused"
XDG_DATA_HOME='rel/dir' $P/install.sh --no-launch > /dev/null 2>&1 && bad "relative accepted" || ok "relative XDG_DATA_HOME refused"
# path with a space works
XDG_DATA_HOME="$T/with space" $P/install.sh --no-launch > $T/o8 2>&1 && grep -q "^Exec=\"$T/with space/p2p-ai-node/program/p2p-node-manager\"" "$T/with space/applications/p2p-ai-node.desktop" && ok "path with a space" || { bad "space"; cat $T/o8; }
# launch: dashboard starts detached, then uninstall stops it
$P/install.sh > $T/o9 2>&1; sleep 4
pgrep -u $(id -u) -f "^$B/program/p2p-node-manager" >/dev/null && ok "launch starts the manager" || bad "launch"
$P/install.sh --uninstall > $T/o10 2>&1 && ok "uninstall" || bad "uninstall"
sleep 1; pgrep -u $(id -u) -f "^$B/program/p2p-node-manager" >/dev/null && bad "manager still running" || ok "uninstall stopped the manager"
[ ! -e $B/program ] && [ ! -e $HOME/.local/bin/p2p-node-manager ] && [ ! -e $HOME/.local/share/applications/p2p-ai-node.desktop ] && ok "program, command, menu removed" || bad "remove"
grep -q keep $B/data/node.json && grep -q "kept your node data" $T/o10 && ok "uninstall keeps data and says where" || bad "data after uninstall"
[ $fail -eq 0 ] && echo "ALL PASS" || { echo FAILED; exit 1; }
