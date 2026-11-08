#!/bin/sh
# deploy/node-native-entrypoint.sh -- container entrypoint shared by every language node image
# (deploy/Dockerfile.node.{cpp,go,rust,typescript,python}).
#
# Purpose: build a NODE-SPEC config file from environment variables and exec the node binary
# of the image's language, so the `p2p-node` Compose service (NODE_LANG=<lang>) and the
# production peer node (deploy/peer-node/compose.yml) run any of the five nodes the same way.
# The node attaches to the gateway's node port (GATEWAY_NODE_LISTEN) with an enrollment token.
#
# Usage:
#   node-native-entrypoint.sh run        build /tmp/node.json and exec the node
#   node-native-entrypoint.sh --version  print the node version (image smoke check)
#   node-native-entrypoint.sh <args...>  pass any other arguments straight to the node binary
#
# Inputs (environment, set by docker-compose.yml; trust boundary = operator configuration):
#   P2P_NODE_LANG                 set by the Dockerfile: cpp | go | rust | typescript | python
#   P2P_NODE_NAME                 node name, [A-Za-z0-9._-]{1,64} (default docker-live-node)
#   P2P_NODE_GATEWAY_URL          the gateway's node port, http(s)://host[:port] (required)
#   P2P_NODE_GATEWAY_ID           the gateway's GATEWAY_ID, [A-Za-z0-9._-]{1,64} (required)
#   P2P_NODE_GATEWAY_PUBKEY_FILE  file holding the gateway's Ed25519 public key, 64 hex (required)
#   P2P_NODE_ENROLL_TOKEN_FILE    file holding the gateway enrollment token (preferred), or
#   P2P_NODE_ENROLL_TOKEN         the token itself (dev stack); one of the two is required
#   P2P_NODE_TLS_CA_FILE          optional CA bundle for an https gateway URL
#   P2P_NODE_TLS_PIN_SHA256       optional SHA-256 of the gateway's leaf certificate (64 hex)
#   P2P_NODE_REQUIRE_HTTPS        optional; "1" refuses a gateway URL that is not https://
#                                 (set by the production peer-node Compose file)
#   P2P_NODE_OLLAMA_URL           the provider's own Ollama, http(s)://host[:port] (required)
#   P2P_NODE_MODELS               comma-separated allowed model tags (required)
#   P2P_NODE_MAX_CPU_UTIL_PCT     optional CPU overload threshold, 1-100
#   P2P_NODE_HEARTBEAT_S          optional heartbeat interval in whole seconds, 1-300 (default 1)
# Outputs: /tmp/node.json (owner-only; holds only public values and file paths),
#   /tmp/enroll_token (owner-only, only when P2P_NODE_ENROLL_TOKEN is used), then the node process.
#
# Security:
#   - Every value is allow-list validated before it is written into JSON, so no value can
#     inject JSON keys or shell syntax (CWE-20, CWE-74, OWASP ASVS V5.1). Values containing a
#     newline are rejected first, because grep matches line by line.
#   - Fails closed: any missing or invalid value exits 2 before the node starts.
#   - The only secret handled is the enrollment token. It is never written into the config or
#     logged: the node reads it from its own file. A token passed in the environment is moved to
#     an owner-only file on tmpfs and removed from the environment before exec, so it is not
#     inherited by the node process (CWE-526). docker inspect still shows container env, which is
#     why a mounted secret file (P2P_NODE_ENROLL_TOKEN_FILE) is preferred outside development.
#   - The node creates its own Ed25519 identity key in the /data volume (owner-only) on first
#     start; the key file is per language because the five implementations do not share one key
#     file format.
#   - An https gateway URL is verified against the system trust store, or the given CA file, and
#     optionally a certificate pin (CWE-295). TLS verification is never turned off here.
#   - allow_pull is always false (the node never downloads models); auto_load only re-loads an
#     allowed model that is already installed (NIST SP 800-53 CM-7).
#   - Runs as the image's non-root user; `exec` replaces the shell so signals reach the node.
# Dependencies: POSIX sh, grep -E, printf (busybox on Alpine, dash on Debian/Ubuntu).
set -eu
# SECURITY: byte-wise character classes, so the allow-list ranges below mean the same thing in
# every image regardless of its locale.
export LC_ALL=C

die() {
    printf '%s\n' "node-native-entrypoint: $*" >&2
    exit 2
}

nl='
'

# check NAME VALUE ERE -- exit 2 unless VALUE is one line that fully matches ERE.
check() {
    case "$2" in
        "" | *"$nl"*) die "$1 is missing or invalid" ;;
    esac
    printf '%s' "$2" | grep -Eqx -- "$3" || die "$1 is invalid"
}

lang="${P2P_NODE_LANG:-}"
case "$lang" in
    cpp | go | rust) node_cmd="/usr/local/bin/p2pnode" ;;
    typescript) node_cmd="node /app/dist/src/cli.js" ;;
    python) node_cmd="python -m p2pnode" ;;
    *) die "P2P_NODE_LANG must be cpp, go, rust, typescript or python" ;;
esac

# Non-"run" invocations go straight to the binary (for example the default CMD --version).
if [ "${1:-run}" != "run" ]; then
    # shellcheck disable=SC2086 # node_cmd is a fixed, trusted word list chosen above
    exec $node_cmd "$@"
fi

name_re='[A-Za-z0-9._-]{1,64}'
url_re='https?://[A-Za-z0-9.-]{1,253}(:[0-9]{1,5})?/?'
model_re='[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}'

node_name="${P2P_NODE_NAME:-docker-live-node}"
check P2P_NODE_NAME "$node_name" "$name_re"
gateway_url="${P2P_NODE_GATEWAY_URL:-}"
check P2P_NODE_GATEWAY_URL "$gateway_url" "$url_re"
# SECURITY: a production node must not send its enrollment token or prompts in clear text over
# a network it does not control (CWE-319). The dev stack uses plain HTTP on an internal network.
case "${P2P_NODE_REQUIRE_HTTPS:-0}" in
    0) ;;
    1) case "$gateway_url" in https://*) ;; *) die "P2P_NODE_GATEWAY_URL must be https:// (P2P_NODE_REQUIRE_HTTPS=1)" ;; esac ;;
    *) die "P2P_NODE_REQUIRE_HTTPS must be 0 or 1" ;;
esac
gateway_id="${P2P_NODE_GATEWAY_ID:-}"
check P2P_NODE_GATEWAY_ID "$gateway_id" "$name_re"
ollama_url="${P2P_NODE_OLLAMA_URL:-}"
check P2P_NODE_OLLAMA_URL "$ollama_url" "$url_re"

pub_file="${P2P_NODE_GATEWAY_PUBKEY_FILE:-}"
[ -n "$pub_file" ] && [ -r "$pub_file" ] || die "P2P_NODE_GATEWAY_PUBKEY_FILE is missing or unreadable"
# The key file is written by the gateway (GATEWAY_NODE_PUBKEY_FILE) or copied from the gateway
# operator; tolerate surrounding whitespace only.
pub="$(tr -d ' \t\r\n' < "$pub_file")"
check "gateway public key" "$pub" '[0-9a-f]{64}'

models="${P2P_NODE_MODELS:-}"
check P2P_NODE_MODELS "$models" "$model_re(,$model_re)*"
# Safe to quote naively: every character was allow-listed above (no quote or backslash).
models_json="$(printf '%s' "$models" | sed 's/[^,][^,]*/"&"/g')"

heartbeat="${P2P_NODE_HEARTBEAT_S:-1}"
check P2P_NODE_HEARTBEAT_S "$heartbeat" '[1-9]|[1-9][0-9]|[12][0-9][0-9]|300'

# SECURITY: enrollment token. Value checks match the nodes' own rules (16-512 printable ASCII,
# no spaces), so a bad token fails here with a clear message instead of a refused hello.
# Every ERE repeat bound in this script stays at or below 255: POSIX only guarantees
# RE_DUP_MAX 255, and musl (Alpine, the Go image) rejects '{16,512}' as a bad regex, which
# stopped the Go node from starting. The token's 16-512 length is checked with ${#...} instead.
token_re='[!-~]+'
token_min=16
token_max=512
path_re='/[A-Za-z0-9._/-]{1,255}'
if [ -n "${P2P_NODE_ENROLL_TOKEN_FILE:-}" ]; then
    check P2P_NODE_ENROLL_TOKEN_FILE "$P2P_NODE_ENROLL_TOKEN_FILE" "$path_re"
    [ -r "$P2P_NODE_ENROLL_TOKEN_FILE" ] || die "P2P_NODE_ENROLL_TOKEN_FILE is unreadable"
    token_file="$P2P_NODE_ENROLL_TOKEN_FILE"
elif [ -n "${P2P_NODE_ENROLL_TOKEN:-}" ]; then
    check P2P_NODE_ENROLL_TOKEN "$P2P_NODE_ENROLL_TOKEN" "$token_re"
    # SECURITY: length bound (CWE-20). LC_ALL=C and the ASCII-only ERE above make ${#...} a byte count.
    token_len=${#P2P_NODE_ENROLL_TOKEN}
    if [ "$token_len" -lt "$token_min" ] || [ "$token_len" -gt "$token_max" ]; then
        die "P2P_NODE_ENROLL_TOKEN is invalid (needs $token_min-$token_max characters)"
    fi
    token_file=/tmp/enroll_token
    # SECURITY: owner-only file on tmpfs (never on a volume, gone when the container stops).
    (umask 077 && printf '%s\n' "$P2P_NODE_ENROLL_TOKEN" > "$token_file")
else
    die "set P2P_NODE_ENROLL_TOKEN_FILE (or P2P_NODE_ENROLL_TOKEN): the gateway refuses nodes without it"
fi
# SECURITY: the node process does not inherit the token through its environment.
unset P2P_NODE_ENROLL_TOKEN

tls_line=""
if [ -n "${P2P_NODE_TLS_CA_FILE:-}${P2P_NODE_TLS_PIN_SHA256:-}" ]; then
    case "$gateway_url" in
        https://*) ;;
        *) die "P2P_NODE_TLS_* needs an https:// P2P_NODE_GATEWAY_URL" ;;
    esac
    ca_json=""
    pin_json=""
    if [ -n "${P2P_NODE_TLS_CA_FILE:-}" ]; then
        check P2P_NODE_TLS_CA_FILE "$P2P_NODE_TLS_CA_FILE" "$path_re"
        [ -r "$P2P_NODE_TLS_CA_FILE" ] || die "P2P_NODE_TLS_CA_FILE is unreadable"
        ca_json="\"ca_file\": \"$P2P_NODE_TLS_CA_FILE\""
    fi
    if [ -n "${P2P_NODE_TLS_PIN_SHA256:-}" ]; then
        check P2P_NODE_TLS_PIN_SHA256 "$P2P_NODE_TLS_PIN_SHA256" '[0-9a-f]{64}'
        pin_json="\"pin_sha256\": \"$P2P_NODE_TLS_PIN_SHA256\""
    fi
    sep=""
    if [ -n "$ca_json" ] && [ -n "$pin_json" ]; then sep=", "; fi
    tls_line="  \"tls\": {$ca_json$sep$pin_json},"
fi

cpu_line=""
if [ -n "${P2P_NODE_MAX_CPU_UTIL_PCT:-}" ]; then
    check P2P_NODE_MAX_CPU_UTIL_PCT "$P2P_NODE_MAX_CPU_UTIL_PCT" '100(\.0+)?|[1-9][0-9]?(\.[0-9]{1,3})?'
    cpu_line="  \"max_cpu_util_pct\": $P2P_NODE_MAX_CPU_UTIL_PCT,"
fi

cfg=/tmp/node.json
# SECURITY: owner-only config file (it holds no secret, but nothing else needs to read it).
umask 077
{
    printf '{\n'
    printf '  "node_name": "%s",\n' "$node_name"
    printf '  "gateway_url": "%s",\n' "$gateway_url"
    printf '  "gateway_id": "%s",\n' "$gateway_id"
    printf '  "gateway_public_key_hex": "%s",\n' "$pub"
    printf '  "identity_key_file": "/data/node-%s.key",\n' "$lang"
    printf '  "enroll_token_file": "%s",\n' "$token_file"
    printf '  "ollama_url": "%s",\n' "$ollama_url"
    printf '  "allowed_models": [%s],\n' "$models_json"
    # SECURITY: never download models; only re-load an allowed model that is installed.
    printf '  "allow_pull": false,\n'
    printf '  "auto_load": true,\n'
    printf '  "heartbeat_interval_s": %s,\n' "$heartbeat"
    # SECURITY: the status server stays on loopback inside the container (CWE-668).
    printf '  "status_listen": "127.0.0.1:8081",\n'
    if [ -n "$cpu_line" ]; then printf '%s\n' "$cpu_line"; fi
    if [ -n "$tls_line" ]; then printf '%s\n' "$tls_line"; fi
    # CPU-only declaration: no GPU is advertised from inside a container without one.
    printf '  "hardware": {"cpu_cores": 2, "ram_gb": 4, "gpus": []}\n'
    printf '}\n'
} > "$cfg"

printf 'node-native-entrypoint: starting %s node %s\n' "$lang" "$node_name" >&2
# shellcheck disable=SC2086 # node_cmd is a fixed, trusted word list chosen above
exec $node_cmd --config "$cfg"
