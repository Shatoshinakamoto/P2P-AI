#!/usr/bin/env bash
# File: scripts/site-image-smoke.sh
# Purpose: smoke test of the Federation Hub site image (deploy/Dockerfile.site): starts it hardened (read-only root, all
#   capabilities dropped, no new privileges, uid 10001, TLS on) and checks the web app, API auth, an admin route, the hub view,
#   accounts, a project written to /data, the read-only root, that npm is gone and that plain HTTP is refused.
# Usage: scripts/site-image-smoke.sh [IMAGE] (default p2p-ai/site:dev; build it first, see docs/commands/site-image-smoke.md).
# Needs: docker, openssl, curl; root or a user that may chown the temporary files to uid 10001 (the container user).
# Security: random throw-away admin key and self-signed certificate in a mktemp folder, removed on exit; the container
#   listens on 127.0.0.1:18080 only; nothing secret is printed. Exit 0 when every check passes, 1 otherwise.
set -euo pipefail
# Container engine: Docker or Podman from P2P_CONTAINER_ENGINE; on Podman `docker` runs podman (W5,
# docs/features/container-engines.md). SECURITY: allow-listed, fixed command names only (CWE-78).
. "$(dirname "${BASH_SOURCE[0]}")/container-engine.sh"
image="${1:-p2p-ai/site:dev}"
work="$(mktemp -d)"
name="site-smoke-$$"
cleanup() { docker rm -f "$name" >/dev/null 2>&1 || true; rm -rf -- "$work"; }
trap cleanup EXIT
head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n' > "$work/admin.key"
chmod 600 "$work/admin.key"; chown 10001:10001 "$work/admin.key"
mkdir "$work/data"; chown 10001:10001 "$work/data"; chmod 700 "$work/data"
# INSECURE - DEV ONLY: throw-away self-signed certificate for 127.0.0.1, so the image runs with TLS as in production.
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -keyout "$work/tls.key" -out "$work/tls.pem" -days 1 \
  -subj /CN=127.0.0.1 -addext subjectAltName=IP:127.0.0.1 >/dev/null 2>&1
chmod 600 "$work/tls.key"; chown 10001:10001 "$work/tls.key"
# The published port reaches the container from the engine's default bridge: Docker's 172.17.0.0/16 (inside
# 172.16.0.0/12), Podman's 10.88.0.0/16. SECURITY: allow only that bridge for the admin routes, never 0.0.0.0/0.
admin_allow=172.16.0.0/12; [ "$P2P_CTR" = podman ] && admin_allow=10.88.0.0/16
docker run -d --name "$name" --read-only --cap-drop ALL --security-opt no-new-privileges -p 127.0.0.1:18080:8080 \
  -v "$work/admin.key:/run/secrets/admin.key:ro" -v "$work/data:/data" \
  -v "$work/tls.pem:/run/secrets/tls.pem:ro" -v "$work/tls.key:/run/secrets/tls.key:ro" \
  -e GATEWAY_TLS_CERT=/run/secrets/tls.pem -e GATEWAY_TLS_KEY=/run/secrets/tls.key \
  -e DGW_ADMIN_ALLOW="$admin_allow" \
  -e GATEWAY_ADMIN_KEY_FILE=/run/secrets/admin.key -e DGW_ACCOUNTS=on -e DGW_ACCOUNTS_FILE=/data/accounts.json \
  "$image" >/dev/null
k="$(cat "$work/admin.key")"; base=https://127.0.0.1:18080
for i in $(seq 1 30); do curl -fsS --cacert "$work/tls.pem" "$base/" -o /dev/null 2>/dev/null && break; sleep 1; done
code() { curl -s --cacert "$work/tls.pem" -o /dev/null -w '%{http_code}' "$@"; }
pass=0; fail=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; pass=$((pass+1)); else echo "FAIL $1 (got $2, want $3)"; fail=$((fail+1)); fi; }
check "web app served" "$(code "$base/")" 200
check "user id is 10001" "$(docker exec "$name" id -u)" 10001
check "API refuses no key" "$(code "$base/v1/models")" 401
check "admin overview with key" "$(code -H "Authorization: Bearer $k" "$base/v1/admin/overview")" 200
check "hub view off by default" "$(curl -s --cacert "$work/tls.pem" -H "Authorization: Bearer $k" "$base/v1/admin/hub")" '{"configured":false}'
check "accounts config" "$(code "$base/v1/accounts/config")" 200
check "project created in /data" "$(code -X POST -H "Authorization: Bearer $k" -H 'Content-Type: application/json' -d '{"name":"smoke"}' "$base/v1/projects")" 201
check "root filesystem read-only" "$(docker exec "$name" sh -c 'touch /app/x 2>/dev/null && echo writable || echo ro')" ro
check "no npm in the image" "$(docker exec "$name" sh -c 'command -v npm || echo none')" none
check "plain HTTP refused" "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:18080/ || true)" 000
[ "$fail" -eq 0 ] || docker logs "$name" 2>&1 | tail -5
echo "passed $pass, failed $fail"
[ "$fail" -eq 0 ]
