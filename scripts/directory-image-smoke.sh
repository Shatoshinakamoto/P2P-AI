#!/usr/bin/env bash
# File: scripts/directory-image-smoke.sh
# Purpose: smoke test of the discovery directory image (deploy/Dockerfile.directory): starts it hardened (read-only root, all
#   capabilities dropped, no new privileges, uid 10001, HTTPS with DIRECTORY_TLS_*) and checks health, the advert list, that a
#   malformed advert is refused, the uid, the read-only root, that npm is gone and that plain HTTP is not served.
# Usage: scripts/directory-image-smoke.sh [IMAGE] (default p2p-ai/directory:dev). See docs/commands/directory-image-smoke.md.
# Needs: docker, openssl, curl; root or a user that may chown the temporary key to uid 10001 (the container user).
# Security: throw-away self-signed certificate in a mktemp folder, removed on exit (INSECURE - DEV ONLY, test only); the
#   container listens on 127.0.0.1:18787 only. Exit 0 when every check passes, 1 otherwise.
set -euo pipefail
# Container engine: Docker or Podman from P2P_CONTAINER_ENGINE; on Podman `docker` runs podman (W5,
# docs/features/container-engines.md). SECURITY: allow-listed, fixed command names only (CWE-78).
. "$(dirname "${BASH_SOURCE[0]}")/container-engine.sh"
image="${1:-p2p-ai/directory:dev}"
work="$(mktemp -d)"
name="directory-smoke-$$"
cleanup() { docker rm -f "$name" >/dev/null 2>&1 || true; rm -rf -- "$work"; }
trap cleanup EXIT
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -keyout "$work/tls.key" -out "$work/tls.pem" -days 1 \
  -subj /CN=127.0.0.1 -addext subjectAltName=IP:127.0.0.1 >/dev/null 2>&1
chmod 600 "$work/tls.key"; chown 10001:10001 "$work/tls.key"
docker run -d --name "$name" --read-only --cap-drop ALL --security-opt no-new-privileges -p 127.0.0.1:18787:8787 \
  -v "$work/tls.pem:/run/secrets/tls.pem:ro" -v "$work/tls.key:/run/secrets/tls.key:ro" \
  -e DIRECTORY_TLS_CERT=/run/secrets/tls.pem -e DIRECTORY_TLS_KEY=/run/secrets/tls.key "$image" >/dev/null
base=https://127.0.0.1:18787
for i in $(seq 1 30); do curl -fsS --cacert "$work/tls.pem" "$base/healthz" -o /dev/null 2>/dev/null && break; sleep 1; done
code() { curl -s --cacert "$work/tls.pem" -o /dev/null -w '%{http_code}' "$@"; }
pass=0; fail=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; pass=$((pass+1)); else echo "FAIL $1 (got $2, want $3)"; fail=$((fail+1)); fi; }
check "health over HTTPS" "$(code "$base/healthz")" 200
check "advert list" "$(code "$base/v1/adverts")" 200
check "malformed advert refused" "$(code -X POST -H 'Content-Type: application/json' -d '{"x":1}' "$base/v1/adverts")" 400
check "user id is 10001" "$(docker exec "$name" id -u)" 10001
check "root filesystem read-only" "$(docker exec "$name" sh -c 'touch /app/x 2>/dev/null && echo writable || echo ro')" ro
check "no npm in the image" "$(docker exec "$name" sh -c 'command -v npm || echo none')" none
check "plain HTTP not served" "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:18787/healthz || true)" 000
[ "$fail" -eq 0 ] || docker logs "$name" 2>&1 | tail -5
echo "passed $pass, failed $fail"
[ "$fail" -eq 0 ]
