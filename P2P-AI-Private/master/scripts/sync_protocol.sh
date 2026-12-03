#!/usr/bin/env bash
# File: master/scripts/sync_protocol.sh
# Purpose: put the PUBLIC decentralized/protocol at the pinned commit (master/PROTOCOL_PIN) into master/protocol, so
#   the registry builds against exactly the bytes every node and gateway uses (ADR-032 M4: the protocol stays public and
#   is not copied into this repository; master/protocol is git-ignored).
# Usage: master/scripts/sync_protocol.sh <path to a P2P-AI checkout that has the pinned commit>
# Security: the commit is read from PROTOCOL_PIN (40 hex, checked) and taken with `git archive` from the object
#   store, so local edits in the checkout never leak in (SLSA source integrity, NIST SP 800-161); no network, no shell
#   evaluation of inputs (CWE-78); temp folder from mktemp, removed on exit.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
src="${1:?usage: sync_protocol.sh <P2P-AI checkout>}"
pin="$(tr -d '[:space:]' < "$here/PROTOCOL_PIN")"
[[ "$pin" =~ ^[0-9a-f]{40}$ ]] || { echo "sync_protocol: PROTOCOL_PIN must be a 40-hex commit" >&2; exit 2; }
git -C "$src" cat-file -e "${pin}^{commit}" 2>/dev/null || { echo "sync_protocol: $src does not have commit $pin (git fetch origin main)" >&2; exit 2; }
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
git -C "$src" archive "$pin" decentralized/protocol | tar -x -C "$tmp"
rm -rf "$here/protocol"
mv "$tmp/decentralized/protocol" "$here/protocol"
printf '%s\n' "$pin" > "$here/protocol/.pin"
echo "sync_protocol: master/protocol is decentralized/protocol at $pin"
