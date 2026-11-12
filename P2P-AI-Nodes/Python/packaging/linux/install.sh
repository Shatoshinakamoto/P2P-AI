#!/usr/bin/env bash
# install.sh -- installs (or removes) the P2P-AI Node for the current Linux user, from the unpacked package
# P2P-AI-Node-linux-<arch>-<version>.tar.gz built by packaging/linux/build.sh (docs/features/node-linux-package.md).
#
# What it does, all inside the user's home folder (the Linux counterpart of the per-user Windows installer):
#   program   ${XDG_DATA_HOME:-~/.local/share}/p2p-ai-node/program   (replaced on every install or update)
#   data      ${XDG_DATA_HOME:-~/.local/share}/p2p-ai-node/data      (node.json, identity key, token, logs; mode 0700,
#                                                                       created empty, KEPT on uninstall)
#   command   ~/.local/bin/p2p-node-manager                           (link to the program)
#   menu      ${XDG_DATA_HOME}/applications/p2p-ai-node.desktop and the icon under icons/hicolor/256x256/apps
#   sign-in   ${XDG_CONFIG_HOME:-~/.config}/autostart/p2p-ai-node.desktop, only with --autostart
#
# Usage:
#   ./install.sh [--autostart] [--no-launch]     install or update, then open the dashboard (unless --no-launch)
#   ./install.sh --uninstall                     remove the program, command, menu and sign-in entries; keep data
#
# Inputs and trust: the package folder this script sits in (checked against MANIFEST.sha256 first) and the user's
# HOME / XDG_DATA_HOME / XDG_CONFIG_HOME. Nothing is downloaded and nothing runs as root.
#
# Security:
# - Refuses to run as root: a per-user install never needs privileges, and a root install would leave the node's
#   identity key in root's home (NIST AC-6, CIS).
# - Every file of the package is checked against MANIFEST.sha256 before anything is copied; a missing, extra or
#   changed file stops the install (NIST SI-7, CWE-345). Verify the downloaded archive against the release's signed
#   SHA256SUMS first: the manifest protects against a broken unpack, the signature against a substituted package.
# - Paths taken from the environment must be absolute and free of characters that a desktop entry would interpret
#   (quotes, backslash, $, backtick, %, newline), because they end up in Exec= lines (CWE-78, CWE-74).
# - The program is copied to a new folder and then renamed into place, so an interrupted update never leaves a
#   half-copied program behind; the old one is removed only after the rename (CWE-367 avoided by renames inside a
#   folder only this user can write).
# - The data folder is created with mode 0700, so other local users cannot read the node's key or token
#   (NIST SC-28, CWE-732). Uninstall never deletes it: it holds the node's identity.
# - The only symbolic links copied are PyInstaller's relative library links listed in LINKS.txt (checked like every
#   other file); existing links at the target paths are replaced, never followed (CWE-59).
# Dependencies: bash, coreutils (sha256sum, cp, mv, ln, install).
set -euo pipefail
umask 022

die() { printf 'error: %s\n' "$*" >&2; exit 1; }
here="$(cd "$(dirname "$0")" && pwd -P)"

autostart=0 launch=1 uninstall=0
while [ $# -gt 0 ]; do
  case "$1" in
    --autostart) autostart=1 ;;
    --no-launch) launch=0 ;;
    --uninstall) uninstall=1 ;;
    -h|--help) sed -n '2,20p' "$0"; exit 0 ;;
    *) die "unknown option: $1 (see --help)" ;;
  esac
  shift
done

# SECURITY: per-user only (see header).
[ "$(id -u)" -ne 0 ] || die "run this as the user who supplies compute, not as root"

# safe_dir NAME VALUE: VALUE must be an absolute path with no character that a desktop entry or a shell would
# interpret. SECURITY: these paths are written into Exec= lines (CWE-78, CWE-74).
safe_dir() {
  case "$2" in
    /*) ;;
    *) die "$1 must be an absolute path" ;;
  esac
  if [[ "$2" == *[\"\'\\\$\`%]* || "$2" == *$'\n'* || "$2" == *$'\t'* ]]; then
    die "$1 contains a character that is not allowed here (quote, backslash, \$, backtick, % or a control character)"
  fi
}
[ -n "${HOME:-}" ] || die "HOME is not set"
safe_dir HOME "$HOME"
data_home="${XDG_DATA_HOME:-$HOME/.local/share}"
config_home="${XDG_CONFIG_HOME:-$HOME/.config}"
safe_dir XDG_DATA_HOME "$data_home"
safe_dir XDG_CONFIG_HOME "$config_home"

base="$data_home/p2p-ai-node"
prog="$base/program"
data="$base/data"
bindir="$HOME/.local/bin"
menu="$data_home/applications/p2p-ai-node.desktop"
icon="$data_home/icons/hicolor/256x256/apps/p2p-ai-node.png"
auto="$config_home/autostart/p2p-ai-node.desktop"

stop_manager() {
  # Stops a running manager from this install (it stops the node it started). Matched by the full program path, so
  # another user's or another install's processes are never touched.
  if command -v pkill >/dev/null 2>&1; then
    pkill -TERM -u "$(id -u)" -f "^$prog/p2p-node-manager( |\$)" 2>/dev/null || true
    sleep 1
  fi
}

if [ "$uninstall" -eq 1 ]; then
  stop_manager
  rm -rf -- "$prog" "$base/program.new" "$base/program.old"
  rm -f -- "$bindir/p2p-node-manager" "$menu" "$icon" "$auto"
  printf 'removed the P2P-AI Node program and its menu and sign-in entries.\n'
  [ -d "$data" ] && printf 'kept your node data (identity key, token, settings, logs) in %s\n' "$data"
  exit 0
fi

# ---- check the package ----
[ -f "$here/MANIFEST.sha256" ] || die "MANIFEST.sha256 is missing: unpack the whole archive and run install.sh from it"
command -v sha256sum >/dev/null 2>&1 || die "sha256sum (coreutils) is required"
# SECURITY: every listed file must match (NIST SI-7) ...
(cd "$here" && sha256sum --quiet --strict -c MANIFEST.sha256) || die "package files do not match MANIFEST.sha256: download and unpack it again"
# ... and nothing may be added next to them (an extra library in program/ would be loaded by the frozen programs).
listed="$(cd "$here" && cut -c67- MANIFEST.sha256 | LC_ALL=C sort)"
present="$(cd "$here" && find . -type f ! -name MANIFEST.sha256 -printf '%P\n' | LC_ALL=C sort)"
[ "$listed" = "$present" ] || die "the package folder holds files that are not in MANIFEST.sha256; unpack it into an empty folder"
# SECURITY: the only symbolic links allowed are the ones listed in LINKS.txt (itself checked above), with exactly the
# listed relative targets, none of which leaves its folder; any other link is refused (CWE-59).
[ -f "$here/LINKS.txt" ] || die "LINKS.txt is missing: unpack the whole archive"
found_links="$(cd "$here" && find . -type l -printf '%P\t%l\n' | LC_ALL=C sort)"
[ "$found_links" = "$(LC_ALL=C sort "$here/LINKS.txt")" ] || die "the package folder holds symbolic links that are not in LINKS.txt; unpack it into an empty folder"
while IFS=$'\t' read -r link target; do
  [ -n "$link" ] || continue
  case "/$target/" in */../*|//*) die "LINKS.txt lists a link that leaves its folder: $link" ;; esac
done < "$here/LINKS.txt"
[ -x "$here/program/p2p-node-manager" ] && [ -x "$here/program/p2pnode" ] || die "program files are missing"

# ---- install ----
mkdir -p "$base" "$bindir" "$(dirname "$menu")" "$(dirname "$icon")"
chmod 0700 "$base"
# SECURITY: the data folder is private to this user (NIST SC-28, CWE-732); an existing one keeps its contents.
mkdir -p "$data"
chmod 0700 "$data"
stop_manager
rm -rf -- "$base/program.new" "$base/program.old"
cp -R -- "$here/program" "$base/program.new"
# Atomic switch: the old program is moved aside, the new one renamed in, then the old one removed.
if [ -e "$prog" ] || [ -L "$prog" ]; then mv -- "$prog" "$base/program.old"; fi
mv -- "$base/program.new" "$prog"
rm -rf -- "$base/program.old"

# SECURITY: ln -sfn replaces an existing link instead of following it (CWE-59).
ln -sfn -- "$prog/p2p-node-manager" "$bindir/p2p-node-manager"
install -m 0644 -- "$here/p2p-ai-node.png" "$icon"

# desktop_entry FILE EXTRA_ARGS NAME: writes a menu or sign-in entry. The paths were checked by safe_dir, and
# EXTRA_ARGS is a constant from this script, so the Exec= line needs no further escaping.
desktop_entry() {
  local tmp
  tmp="$(mktemp "$(dirname "$1")/.p2p-ai-node.XXXXXX")"
  {
    printf '[Desktop Entry]\nType=Application\nVersion=1.5\nName=%s\n' "$3"
    printf 'Comment=Open the P2P-AI Node dashboard and tray icon\n'
    printf 'Exec="%s" --config "%s" --tray%s\n' "$prog/p2p-node-manager" "$data/node.json" "$2"
    printf 'Path=%s\nIcon=p2p-ai-node\nTerminal=false\nCategories=Network;Utility;\n' "$data"
  } > "$tmp"
  chmod 0644 "$tmp"
  mv -f -- "$tmp" "$1"
}
desktop_entry "$menu" "" "P2P-AI Node"
if [ "$autostart" -eq 1 ]; then
  mkdir -p "$(dirname "$auto")"
  desktop_entry "$auto" " --start-node --no-browser" "P2P-AI Node (start at sign-in)"
else
  rm -f -- "$auto"
fi

printf 'installed the P2P-AI Node in %s\n' "$prog"
printf 'node data (settings, identity key, token, logs): %s\n' "$data"
printf 'menu entry: P2P-AI Node; command: %s\n' "$bindir/p2p-node-manager"
[ "$autostart" -eq 1 ] && printf 'the node starts when you sign in (remove with: %s --uninstall, or delete %s)\n' "$0" "$auto"
case ":${PATH:-}:" in *":$bindir:"*) ;; *) printf 'note: %s is not on your PATH; use the menu entry or the full path\n' "$bindir" ;; esac
command -v ollama >/dev/null 2>&1 || printf 'note: Ollama was not found. The node serves models through Ollama: https://ollama.com/download\n'

if [ "$launch" -eq 1 ]; then
  # Starts the dashboard in the background, detached from this terminal; its log goes to the data folder.
  (cd "$data" && nohup "$prog/p2p-node-manager" --config "$data/node.json" --tray >/dev/null 2>&1 &)
  printf 'opening the dashboard in your browser; finish the first-run settings there\n'
fi
