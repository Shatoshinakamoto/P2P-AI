#!/bin/sh
# deploy/probe-platform.sh -- write the capability record v1 of this container to stdout.
#
# Purpose: docs/platform-roadmap.md phase 2. A node image runs this at start-up (from
# deploy/node-native-entrypoint.sh) to find out which OS it runs and which language toolchains
# are installed, and hands the JSON to the node as platform_file (NODE-SPEC section 10). The node
# sends it to the gateway as "platform" in its capabilities; the gateway uses it to route requests
# that carry "requirements" (P2P-AI-Gateways/Go/internal/gateway/platform_caps.go).
#
# Usage: probe-platform.sh > /tmp/platform.json
#
# Inputs (environment; trust boundary = the image and its operator):
#   P2P_NODE_LANG        the node's own language (cpp | go | rust | typescript | python), optional
#   P2P_NODE_IMAGE_NAME  image name to report (default p2p-node)
#   P2P_NODE_IMAGE_TAG   image tag to report (default: P2P_NODE_LANG, or left out)
#   P2P_NODE_IMAGE_DIGEST registry digest of the image ("sha256:" + 64 hex), optional. An image cannot
#                        know its own registry digest, so the operator sets it (the sandbox runner passes
#                        P2P_SANDBOX_IMAGE_DIGEST). With the signed toolchain manifest of a release the
#                        gateway checks the claims against that digest (docs/features/toolchain-manifests.md)
#   P2P_NODE_MCP_TOOLKIT optional "name:version" of a bundled MCP toolkit (phase 5)
#   P2P_NODE_MCP_TOOLKITS optional comma-separated "name:version" list of every bundled MCP toolkit
#                        (ADR-019; written as mcp_toolkits, P2P_NODE_MCP_TOOLKIT as its first entry)
# Output: one JSON object on stdout. Exit 0 on success, 2 when no valid record can be written.
#
# Security:
#   - The record is a routing hint, never a permission (roadmap section 3). The gateway re-checks
#     every field; this script still allow-lists every value it prints with the same patterns, so
#     a strange `--version` banner cannot inject JSON, HTML or newlines (CWE-20, CWE-74, CWE-117).
#     A value that does not match is left out, never escaped and passed through.
#   - Only a fixed list of tool names is probed, found through a fixed PATH (CWE-426); each probe
#     runs with a 5 second limit when `timeout` exists, so a hanging binary cannot stall start-up
#     (CWE-400). Nothing from the environment is executed.
#   - No secret is read or printed. Runs as the image's non-root user.
# Dependencies: POSIX sh, grep -E, head, tr, uname (busybox, dash or bash).
set -eu
export LC_ALL=C
# SECURITY: fixed search path, so a writable directory earlier in PATH cannot shadow a probe (CWE-426).
# /usr/local/go/bin and /usr/local/cargo/bin are where the official Go and Rust images install.
PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/usr/local/go/bin:/usr/local/cargo/bin
export PATH

# Allow-list patterns; keep them equal to platform_caps.go. ERE repeat bounds stay <= 255 (musl).
word_re='[a-z0-9][a-z0-9._-]{0,31}'
lang_re='[a-z][a-z0-9+#._-]{0,31}'
ver_re='[0-9]{1,6}(\.[0-9]{1,6}){0,3}'
tag_re='[A-Za-z0-9][A-Za-z0-9._-]{0,127}'
digest_re='sha256:[0-9a-f]{64}'

matches() { printf '%s' "$1" | grep -Eqx -- "$2"; }

with_limit() {
    if command -v timeout >/dev/null 2>&1; then timeout 5 "$@"; else "$@"; fi
}

# version_of CMD ARG [LINE_ERE] -- first dotted number in the output of "CMD ARG", or "" when
# none. With LINE_ERE only lines matching it are searched (java prints JAVA_TOOL_OPTIONS first,
# whose values can look like versions).
version_of() {
    out=$(with_limit "$1" "$2" 2>&1 | head -n 5) || true
    if [ -n "${3:-}" ]; then out=$(printf '%s\n' "$out" | grep -E -- "$3") || true; fi
    printf '%s' "$out" | grep -Eo '[0-9]{1,6}(\.[0-9]{1,6}){1,3}' | head -n 1 || true
}

have() { command -v "$1" >/dev/null 2>&1; }

chains=""
# add_chain LANGUAGE RUNTIME VERSION TOOL... -- append one toolchain entry when every part is valid.
add_chain() {
    c_lang=$1 c_rt=$2 c_ver=$3
    shift 3
    matches "$c_lang" "$lang_re" || return 0
    matches "$c_ver" "$ver_re" || return 0
    entry="{\"language\": \"$c_lang\""
    if [ -n "$c_rt" ] && matches "$c_rt" "$lang_re"; then entry="$entry, \"runtime\": \"$c_rt\""; fi
    entry="$entry, \"version\": \"$c_ver\""
    tools=""
    n=0
    for t in "$@"; do
        # A tool counts when its command exists, or when it is one of the Python modules found below.
        case " $py_mods " in
            *" $t "*) ;;
            *) have "$t" || continue ;;
        esac
        matches "$t" "$word_re" || continue
        n=$((n + 1))
        [ "$n" -le 16 ] || break
        if [ -n "$tools" ]; then tools="$tools, \"$t\""; else tools="\"$t\""; fi
    done
    if [ -n "$tools" ]; then entry="$entry, \"tools\": [$tools]"; fi
    entry="$entry}"
    if [ -n "$chains" ]; then chains="$chains, $entry"; else chains="$entry"; fi
}

# ---- Toolchains: a fixed list, probed only when the binary exists.
# Python data modules (the dev-data image) are listed as python tools, so a run can ask for them
# ({"tools": ["pandas"]}). Only this fixed list is checked, and find_spec does not import them.
# -E ignores PYTHON* variables and -P leaves the current directory off sys.path, so the check cannot
# load planted code (CWE-427). Not -I: on RHEL/UBI it also drops /usr/local site-packages, where pip
# installs the modules, so the probe would miss them (found on the PC, 2026-11-11).
py_mods=""
if have python3; then
    py_mods=$(python3 -E -P -c 'import importlib.util as u
print(" ".join(m for m in ("numpy", "pandas", "pyarrow") if u.find_spec(m)))' 2>/dev/null || true)
    # pyright-langserver: the universal image's Python language server (ADR-035 U2b).
    add_chain python "" "$(version_of python3 --version)" pip3 pip pytest numpy pandas pyarrow pyright pyright-langserver
fi
py_mods=""
# desktop-commander: the fixed client of the opt-in Desktop Commander image (docs/features/desktop-commander-upstream.md).
# tsc, typescript-language-server: the universal image's TypeScript tools (ADR-035 U2b).
if have node; then add_chain javascript node "$(version_of node --version)" npm npx chromium desktop-commander tsc typescript-language-server; fi
# gopls, gitleaks, osv-scanner: Go programs of the universal image (language server, secret and dependency scans).
if have go; then add_chain go "" "$(version_of go version)" gofmt gopls gitleaks osv-scanner; fi
if have rustc; then add_chain rust "" "$(version_of rustc --version)" cargo rustfmt; fi
if have gcc; then add_chain c gcc "$(version_of gcc --version)" make cmake; fi
if have g++; then add_chain c++ g++ "$(version_of g++ --version)" make cmake; fi
if have clang; then add_chain c clang "$(version_of clang --version)" make cmake; fi
if have java; then add_chain java "" "$(version_of java -version 'version "')"; fi

# ---- Operating system.
family=$(uname -s | tr 'A-Z' 'a-z')
case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    armv7l) arch=arm ;;
    *) arch=$(uname -m | tr 'A-Z' 'a-z') ;;
esac
matches "$family" "$word_re" || { printf '%s\n' "probe-platform: unknown OS family" >&2; exit 2; }
matches "$arch" "$word_re" || { printf '%s\n' "probe-platform: unknown architecture" >&2; exit 2; }
distro="" distro_ver=""
if [ -r /etc/os-release ]; then
    # SECURITY: os-release is parsed, never sourced, so it cannot run code (CWE-94).
    distro=$(grep -E '^ID=' /etc/os-release | head -n 1 | cut -d= -f2- | tr -d '"' | tr 'A-Z' 'a-z') || true
    distro_ver=$(grep -E '^VERSION_ID=' /etc/os-release | head -n 1 | cut -d= -f2- | tr -d '"') || true
fi
os="{\"family\": \"$family\", \"arch\": \"$arch\""
if [ -n "$distro" ] && matches "$distro" "$word_re"; then os="$os, \"distro\": \"$distro\""; fi
if [ -n "$distro_ver" ] && matches "$distro_ver" "$ver_re"; then os="$os, \"version\": \"$distro_ver\""; fi
os="$os}"

# ---- Image and node language.
extra=""
lang="${P2P_NODE_LANG:-}"
if [ -n "$lang" ] && matches "$lang" "$lang_re"; then extra="$extra, \"node_language\": \"$lang\""; fi
img_name="${P2P_NODE_IMAGE_NAME:-p2p-node}"
img_tag="${P2P_NODE_IMAGE_TAG:-$lang}"
if matches "$img_name" "$tag_re"; then
    img="{\"name\": \"$img_name\""
    if [ -n "$img_tag" ] && matches "$img_tag" "$tag_re"; then img="$img, \"tag\": \"$img_tag\""; fi
    # SECURITY: only the exact digest form is written; anything else is left out, never escaped (CWE-20, CWE-74).
    img_digest="${P2P_NODE_IMAGE_DIGEST:-}"
    if [ -n "$img_digest" ] && matches "$img_digest" "$digest_re"; then img="$img, \"digest\": \"$img_digest\""; fi
    extra="$extra, \"image\": $img}"
fi
# ---- MCP toolkits (ADR-019). P2P_NODE_MCP_TOOLKITS lists every bundled toolkit; the single
# P2P_NODE_MCP_TOOLKIT stays for older images and readers and is written as the first entry. Each
# entry is "name:version"; an entry that fails its pattern is left out (never escaped), a name is
# written once, and at most 16 entries are written (the gateway's bound, CWE-770).
kits="" first_name="" first_ver="" seen_names=" " n_kits=0
add_kit() {
    k_name=${1%%:*} k_ver=${1#*:}
    [ "$1" != "$k_name" ] || return 0                       # no ":" in the entry
    matches "$k_name" "$word_re" || return 0
    matches "$k_ver" "$ver_re" || return 0
    case "$seen_names" in *" $k_name "*) return 0 ;; esac   # SECURITY: one entry per name (CWE-20)
    [ "$n_kits" -lt 16 ] || return 0
    n_kits=$((n_kits + 1))
    seen_names="$seen_names$k_name "
    entry="{\"name\": \"$k_name\", \"version\": \"$k_ver\"}"
    if [ -n "$kits" ]; then kits="$kits, $entry"; else kits="$entry"; first_name=$k_name; first_ver=$k_ver; fi
}
if [ -n "${P2P_NODE_MCP_TOOLKIT:-}" ]; then add_kit "$P2P_NODE_MCP_TOOLKIT"; fi
if [ -n "${P2P_NODE_MCP_TOOLKITS:-}" ]; then
    # The list is split on commas only; spaces around an entry are removed.
    rest=$P2P_NODE_MCP_TOOLKITS,
    while [ -n "$rest" ]; do
        item=${rest%%,*}
        rest=${rest#*,}
        while [ "${item# }" != "$item" ]; do item=${item# }; done   # trim leading spaces
        while [ "${item% }" != "$item" ]; do item=${item% }; done   # trim trailing spaces
        [ -n "$item" ] && add_kit "$item"
    done
fi
if [ -n "$kits" ]; then
    extra="$extra, \"mcp_toolkit\": {\"name\": \"$first_name\", \"version\": \"$first_ver\"}, \"mcp_toolkits\": [$kits]"
fi

printf '{"capabilities_version": 1, "os": %s%s, "toolchains": [%s]}\n' "$os" "$extra" "$chains"
