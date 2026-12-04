#!/usr/bin/env bash
# File: deploy/master-init.sh
# Purpose: one-time setup of deploy/secrets/ and deploy/.env for deploy/compose.yml (ADR-032 phase 3).
# Usage:
#   deploy/master-init.sh --p2p-ai DIR --local-test                 # everything for a local test run, incl. a TEST root key
#   deploy/master-init.sh --p2p-ai DIR [--tunnel-token-file F] [--build-ca F]
#                                                                    # real server: prints the online public key; then
#   deploy/master-init.sh --online-cert FILE                         # install the certificate the OFFLINE root signed
# Options:
#   --p2p-ai DIR            P2P-AI checkout (ADR-032 phase 2 or later) that the images are built from; required first time
#   --local-test            also make a TEST root key (deploy/secrets/TEST-root.seed) and sign the online key with it;
#                           sets REGISTRY_ALLOW_PRIVATE for compose.local.yml. Never for the real master.
#   --tunnel-token-file F   Cloudflare Tunnel token (from the dashboard) for the `tunnel` profile; copied 0600
#   --build-ca F            CA of a TLS-inspecting proxy, used only while images build (optional)
#   --online-cert F         the online key certificate from `keytool cert` on the offline machine
#   -h, --help              this text
# Exit codes: 0 ok, 2 bad usage or a check failed (nothing is overwritten).
# Security:
#   - set -euo pipefail, quoted variables, mktemp-free (files are created in place with umask 077), no eval (STIG
#     bash rules, CWE-78).
#   - Keys come from the CSPRNG (openssl rand, keytool new-key) and are written 0600; nothing secret is printed, only
#     public keys (CWE-532, CWE-338). Existing secrets are never overwritten (no silent key replacement).
#   - The ROOT key is never made here for the real master (NIST SP 800-57): only --local-test makes a TEST root,
#     named so it cannot be mistaken.
#   - Origin TLS: a private P-256 CA and a certificate for "hub" that only the tunnel container trusts (NIST SC-8).
#   - File owners: the services run as UID 10001 (hub, registry), 10008 (stuns), 65532 (cloudflared); the key files
#     are given to those UIDs with one throwaway root container (pinned Alpine), because a 0600 file of another owner
#     cannot be read by a non-root service.
set -euo pipefail
umask 077
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
sec="$here/secrets"
env_file="$here/.env"
alpine="alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf"
die() { echo "master-init: $*" >&2; exit 2; }
usage() { sed -n '3,15p' "$0" | sed 's/^# \{0,1\}//'; }

p2p="" local_test=0 token_file="" build_ca="" online_cert=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --p2p-ai) [[ $# -ge 2 ]] || die "--p2p-ai needs a folder"; p2p="$2"; shift 2 ;;
    --local-test) local_test=1; shift ;;
    --tunnel-token-file) [[ $# -ge 2 ]] || die "--tunnel-token-file needs a file"; token_file="$2"; shift 2 ;;
    --build-ca) [[ $# -ge 2 ]] || die "--build-ca needs a file"; build_ca="$2"; shift 2 ;;
    --online-cert) [[ $# -ge 2 ]] || die "--online-cert needs a file"; online_cert="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown option $1 (see --help)" ;;
  esac
done
for t in openssl node docker; do command -v "$t" >/dev/null || die "$t is required"; done
keytool=(node "$here/../master/registry/dist/registry/src/keytool.js")

give() { # give UID FILE...: hand key files to a service user (see header)
  local uid="$1"; shift
  local names=()
  for f in "$@"; do names+=("/s/$(basename "$f")"); done
  docker run --rm --network none --user 0 -v "$sec:/s" "$alpine" chown "$uid:$uid" "${names[@]}" >/dev/null
}

# ---- second step on a real server: install the certificate from the offline root -------------------------------
if [[ -n "$online_cert" ]]; then
  [[ -d "$sec" ]] || die "run the first step first"
  [[ -e "$sec/online.cert.json" && -s "$sec/online.cert.json" ]] && die "secrets/online.cert.json already exists (remove it to replace)"
  install -m 0644 "$online_cert" "$sec/online.cert.json"
  echo "master-init: certificate installed; start with: docker compose -f deploy/compose.yml up -d --build"
  exit 0
fi

[[ -n "$p2p" ]] || die "--p2p-ai DIR is required"
p2p="$(cd "$p2p" && pwd)"
[[ -f "$p2p/P2P-AI-Gateways/Go/internal/gateway/master.go" ]] || die "$p2p is not a P2P-AI checkout with ADR-032 phase 2"
[[ -e "$sec" ]] && die "deploy/secrets already exists; nothing was changed (move it away to start over)"

# The registry's keytool must be built (it also syncs the pinned public protocol).
"$here/../master/scripts/sync_protocol.sh" "$p2p" >/dev/null
(cd "$here/../master/registry" && npm ci --no-audit --no-fund >/dev/null && npm run build >/dev/null)

mkdir -m 0700 "$sec"
openssl rand -hex 24 > "$sec/hub_admin_key"
openssl rand -hex 32 > "$sec/hub_signing_key"
online_pub="$("${keytool[@]}" new-key "$sec/online.seed" | sed -n 's/.*"public_key":"\([^"]*\)".*/\1/p')"
stuns_pub="$("${keytool[@]}" new-key "$sec/stuns.seed" | sed -n 's/.*"public_key":"\([^"]*\)".*/\1/p')"

# Origin TLS for the tunnel -> hub hop (private CA, 1 year).
openssl ecparam -name prime256v1 -genkey -noout -out "$sec/origin-ca.key"
openssl req -x509 -new -key "$sec/origin-ca.key" -sha256 -days 365 -subj "/CN=p2p-master origin CA" \
  -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" -out "$sec/origin-ca.pem" 2>/dev/null
openssl ecparam -name prime256v1 -genkey -noout -out "$sec/origin.key"
openssl req -new -key "$sec/origin.key" -subj "/CN=hub" -out "$sec/origin.csr" 2>/dev/null
printf 'subjectAltName=DNS:hub,DNS:localhost,IP:127.0.0.1\nextendedKeyUsage=serverAuth\nbasicConstraints=CA:FALSE\nkeyUsage=critical,digitalSignature\n' > "$sec/origin.ext"
openssl x509 -req -in "$sec/origin.csr" -CA "$sec/origin-ca.pem" -CAkey "$sec/origin-ca.key" -CAcreateserial -sha256 -days 365 \
  -extfile "$sec/origin.ext" -out "$sec/origin.crt" 2>/dev/null
# SECURITY: the origin CA key is not needed after issuing; it does not stay on the server (renewal = a new CA).
rm -f "$sec/origin.csr" "$sec/origin.ext" "$sec/origin-ca.srl" "$sec/origin-ca.key"
chmod 0644 "$sec/origin-ca.pem" "$sec/origin.crt"

if [[ -n "$token_file" ]]; then install -m 0600 "$token_file" "$sec/tunnel_token"; else : > "$sec/tunnel_token"; fi
if [[ -n "$build_ca" ]]; then install -m 0644 "$build_ca" "$sec/build_ca.pem"; else : > "$sec/build_ca.pem"; chmod 0644 "$sec/build_ca.pem"; fi

{
  echo "# deploy/.env: made by master-init.sh $(date -u +%Y-%m-%d). No secrets in this file."
  echo "P2P_AI_DIR=$p2p"
  echo "MASTER_STUNS_KEYS=$stuns_pub"
} > "$env_file"

if [[ "$local_test" == 1 ]]; then
  # SECURITY-WARNING: a TEST root key on this machine, for local runs only. The real root stays offline.
  root_pub="$("${keytool[@]}" new-key "$sec/TEST-root.seed" | sed -n 's/.*"public_key":"\([^"]*\)".*/\1/p')"
  "${keytool[@]}" cert "$sec/TEST-root.seed" "$online_pub" 30 "$sec/online.cert.json" >/dev/null
  chmod 0644 "$sec/online.cert.json"
  { echo "MASTER_STUNS_PUBLIC_HOST=stuns"; echo "MASTER_TEST_ROOT_PUBLIC_KEY=$root_pub"; } >> "$env_file"
fi

give 10001 "$sec/hub_admin_key" "$sec/hub_signing_key" "$sec/origin.key" "$sec/online.seed"
give 10008 "$sec/stuns.seed"
give 65532 "$sec/tunnel_token"
chmod 0644 "$env_file"

echo "master-init: deploy/secrets and deploy/.env are ready."
echo "online public key (give it to the root key holder): $online_pub"
echo "stuns public key: $stuns_pub"
if [[ "$local_test" == 1 ]]; then
  echo "TEST root public key (pin it in local tests only): $root_pub"
  echo "next: docker compose -f deploy/compose.yml -f deploy/compose.local.yml --profile stuns up -d --build"
else
  echo "next: on the offline machine: keytool cert <root.seed> $online_pub 90 online.cert.json"
  echo "      then: deploy/master-init.sh --online-cert online.cert.json"
fi
