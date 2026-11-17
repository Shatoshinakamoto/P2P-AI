#!/usr/bin/env bash
# Checks that compose.yml loads gateway-settings.env and that its own environment entries win. Placeholder values only.
set -euo pipefail
cd "$1"
f=gateway-settings.env
[ -e "$f" ] && { echo "refusing: $f already exists"; exit 2; }
trap 'rm -f -- "$f"' EXIT
export P2P_GATEWAY_ID=placeholder P2P_NODE_MODELS=placeholder P2P_GATEWAY_NODE_URL=https://gateway:8090 P2P_NODE_NAME=placeholder
echo "== without the file"; docker compose --profile gateway config -q && echo "config ok without $f"
printf 'GATEWAY_IP_RATE_RPS=7\nGATEWAY_P2P_ONLY=false\n' > "$f"
echo "== with GATEWAY_IP_RATE_RPS=7 and GATEWAY_P2P_ONLY=false saved"
out="$(docker compose --profile gateway config)"
echo "$out" | grep -E 'GATEWAY_IP_RATE_RPS|GATEWAY_P2P_ONLY'
echo "$out" | grep -q 'GATEWAY_IP_RATE_RPS: "7"' && echo "PASS saved setting reaches the gateway"
echo "$out" | grep -q 'GATEWAY_P2P_ONLY: "true"' && echo "PASS compose.yml's own value wins over the file"
