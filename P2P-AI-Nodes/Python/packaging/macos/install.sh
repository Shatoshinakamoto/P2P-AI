#!/bin/bash
# install.sh -- installs (or removes) the P2P-AI Node for the current macOS user, from the unpacked package
# P2P-AI-Node-macos-arm64-<version>.zip built by packaging/macos/build.sh (docs/features/node-macos-package.md).
#
# What it does, all inside the user's home folder (no administrator password):
#   app       ~/Applications/P2P-AI-Node.app                       (replaced on every install or update)
#   data      ~/Library/Application Support/P2P-AI-Node            (node.json, identity key, token, logs; mode 0700,
#                                                                  KEPT on uninstall)
#   sign-in   ~/Library/LaunchAgents/org.p2p-ai.node.plist         (only with --autostart: starts the manager and the
#                                                                  node at sign-in, without opening the browser)
#
# Usage:
#   ./install.sh [--autostart] [--no-launch]     install or update, then open the dashboard (unless --no-launch)
#   ./install.sh --uninstall                     remove the app and the sign-in entry; keep the data folder
#
# Inputs and trust: the package folder this script sits in (checked against MANIFEST.sha256 and LINKS.txt first)
# and HOME. Nothing is downloaded and nothing runs as root.
#
# Security:
# - Refuses root: a per-user install never needs it (NIST AC-6).
# - Every file is checked against MANIFEST.sha256; unlisted files and links that are not exactly as in LINKS.txt are
#   refused, and every link target must stay inside the package (NIST SI-7, CWE-345, CWE-59). Check the download
#   against the release's signed SHA256SUMS first: the manifest catches a broken unpack, the signature a substituted
#   package.
# - The quarantine flag macOS puts on downloaded files is NOT removed: Gatekeeper still checks the app (a signed and
#   notarised build opens normally; an unsigned build must be allowed once in System Settings > Privacy & Security).
# - HOME must be absolute and free of characters that would change the meaning of the LaunchAgent property list
#   (&, <, >, quotes, backslash, control characters); the list is written with fixed text around checked paths
#   (CWE-91, CWE-74).
# - The data folder is created with mode 0700 (NIST SC-28, CWE-732); uninstall never deletes it.
# - The app is copied to a new name and renamed into place, so an interrupted update never leaves half an app.
# - Written for the bash 3.2 that macOS ships. Dependencies: shasum, ditto, launchctl, open, pkill (all part of macOS).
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
    -h|--help) sed -n '2,18p' "$0"; exit 0 ;;
    *) die "unknown option: $1 (see --help)" ;;
  esac
  shift
done
[ "$(id -u)" -ne 0 ] || die "run this as the user who supplies compute, not with sudo"
[ -n "${HOME:-}" ] || die "HOME is not set"
case "$HOME" in /*) ;; *) die "HOME must be an absolute path" ;; esac
# SECURITY: these characters would need escaping in the property list (CWE-91).
case "$HOME" in *[\&\<\>\"\'\\]*|*[[:cntrl:]]*) die "HOME contains a character that is not allowed here" ;; esac

apps="$HOME/Applications"
app="$apps/P2P-AI-Node.app"
data="$HOME/Library/Application Support/P2P-AI-Node"
agents="$HOME/Library/LaunchAgents"
plist="$agents/org.p2p-ai.node.plist"
label="org.p2p-ai.node"
uid="$(id -u)"

stop_all() {
  # Unload the sign-in entry (if loaded) and stop a manager started from this app (it stops the node it started).
  # Matched by the full program path and this user's uid, so nothing else is touched.
  launchctl bootout "gui/$uid/$label" >/dev/null 2>&1 || true
  pkill -TERM -u "$uid" -f "^$app/Contents/MacOS/p2p-node-manager( |\$)" >/dev/null 2>&1 || true
  sleep 1
}

if [ "$uninstall" -eq 1 ]; then
  stop_all
  rm -rf -- "$app" "$apps/.P2P-AI-Node.app.new" "$apps/.P2P-AI-Node.app.old"
  rm -f -- "$plist"
  printf 'removed the P2P-AI Node app and its sign-in entry.\n'
  if [ -d "$data" ]; then printf 'kept your node data (identity key, token, settings, logs) in %s\n' "$data"; fi
  exit 0
fi

# ---- check the package ----
[ -f "$here/MANIFEST.sha256" ] || die "MANIFEST.sha256 is missing: unpack the whole archive and run install.sh from it"
[ -f "$here/LINKS.txt" ] || die "LINKS.txt is missing: unpack the whole archive"
# SECURITY: every listed file must match (NIST SI-7) ...
(cd "$here" && shasum -a 256 -c --status MANIFEST.sha256) || die "package files do not match MANIFEST.sha256: download and unpack it again"
# ... nothing may be added (an extra library inside the app would be loaded) ...
listed="$(cd "$here" && cut -c67- MANIFEST.sha256 | LC_ALL=C sort)"
present="$(cd "$here" && find . -type f ! -name MANIFEST.sha256 | sed 's#^\./##' | LC_ALL=C sort)"
[ "$listed" = "$present" ] || die "the package folder holds files that are not in MANIFEST.sha256; unpack it into an empty folder"
# ... and links must be exactly the listed ones, each staying inside the package (CWE-59).
found="$(cd "$here" && find . -type l | sed 's#^\./##' | LC_ALL=C sort | while IFS= read -r l; do printf '%s\t%s\n' "$l" "$(readlink "$l")"; done)"
[ "$found" = "$(LC_ALL=C sort "$here/LINKS.txt")" ] || die "the package folder holds links that are not in LINKS.txt; unpack it into an empty folder"

# inside LINK TARGET: succeeds when TARGET, read relative to LINK's folder, stays inside the package root.
inside() {
  local dir="${1%/*}" part depth=0 rest
  [ "$dir" = "$1" ] && dir=""
  case "$2" in /*) return 1 ;; esac
  # depth of the link's folder below the package root
  rest="$dir"
  while [ -n "$rest" ]; do
    part="${rest%%/*}"
    case "$part" in ""|.) ;; ..) return 1 ;; *) depth=$((depth + 1)) ;; esac
    if [ "$rest" = "$part" ]; then rest=""; else rest="${rest#*/}"; fi
  done
  rest="$2"
  while [ -n "$rest" ]; do
    part="${rest%%/*}"
    case "$part" in ""|.) ;; ..) depth=$((depth - 1)); [ "$depth" -ge 0 ] || return 1 ;; *) depth=$((depth + 1)) ;; esac
    if [ "$rest" = "$part" ]; then rest=""; else rest="${rest#*/}"; fi
  done
  return 0
}
tab="$(printf '\t')"
while IFS="$tab" read -r link target; do
  [ -n "$link" ] || continue
  inside "$link" "$target" || die "LINKS.txt lists a link that leaves the package: $link"
done < "$here/LINKS.txt"
[ -x "$here/P2P-AI-Node.app/Contents/MacOS/p2p-node-manager" ] && [ -x "$here/P2P-AI-Node.app/Contents/MacOS/p2pnode" ] || die "the app's programs are missing"

# ---- install ----
mkdir -p "$apps" "$agents"
# SECURITY: private data folder (NIST SC-28, CWE-732); an existing one keeps its contents.
mkdir -p "$data"
chmod 0700 "$data"
stop_all
rm -rf -- "$apps/.P2P-AI-Node.app.new" "$apps/.P2P-AI-Node.app.old"
# ditto keeps the bundle's links, extended attributes (including quarantine) and code signature.
ditto "$here/P2P-AI-Node.app" "$apps/.P2P-AI-Node.app.new"
if [ -e "$app" ] || [ -L "$app" ]; then mv -- "$app" "$apps/.P2P-AI-Node.app.old"; fi
mv -- "$apps/.P2P-AI-Node.app.new" "$app"
rm -rf -- "$apps/.P2P-AI-Node.app.old"

if [ "$autostart" -eq 1 ]; then
  tmp="$(mktemp "$agents/.org.p2p-ai.node.XXXXXX")"
  # Fixed property list; the only variable parts are the checked paths above.
  cat > "$tmp" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>$label</string>
  <key>ProgramArguments</key>
  <array>
    <string>$app/Contents/MacOS/p2p-node-manager</string>
    <string>--config</string>
    <string>$data/node.json</string>
    <string>--tray</string>
    <string>--start-node</string>
    <string>--no-browser</string>
  </array>
  <key>WorkingDirectory</key><string>$data</string>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><false/>
  <key>ProcessType</key><string>Interactive</string>
</dict>
</plist>
PLIST
  chmod 0644 "$tmp"
  mv -f -- "$tmp" "$plist"
  launchctl bootstrap "gui/$uid" "$plist" >/dev/null 2>&1 || printf 'note: the sign-in entry takes effect at your next sign-in\n'
else
  rm -f -- "$plist"
fi

printf 'installed the P2P-AI Node in %s\n' "$app"
printf 'node data (settings, identity key, token, logs): %s\n' "$data"
if [ "$autostart" -eq 1 ]; then
  printf 'the node starts when you sign in and is starting now; open the dashboard from its menu-bar icon (remove with: %s --uninstall)\n' "$0"
fi
command -v ollama >/dev/null 2>&1 || [ -d /Applications/Ollama.app ] || printf 'note: Ollama was not found. The node serves models through Ollama: https://ollama.com/download\n'

if [ "$launch" -eq 1 ] && [ "$autostart" -eq 0 ]; then
  # Started through Launch Services, so Gatekeeper checks the app as for a double-click. Finder starts it without
  # arguments; the app then uses the same data folder (packaging/windows/entry_manager.py).
  open "$app" || printf 'note: macOS did not open the app; open it from ~/Applications (an unsigned build must be allowed once in System Settings > Privacy & Security)\n'
  printf 'opening the dashboard in your browser; finish the first-run settings there\n'
fi
