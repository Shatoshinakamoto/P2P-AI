#!/bin/bash
# PC run dk9: a gateway-only stack (D:\p2p-ai-ci\dk9, project p2p-volunteer) and a node-only stack with a MOCK
# Ollama (D:\p2p-ai-ci\dk9nd, project p2p-volnode) that joins it over the PC's LAN address, so the desktop app can
# list, approve and revoke a real attached node. The owner's Ollama is not used. Taken down by dk9-down.sh.
# SECURITY: the token and admin key are passed as files only and never echoed (CWE-532).
set -uo pipefail
export PATH=/usr/bin:/mingw64/bin:$PATH
mkdir -p /d/p2p-ai-ci/tmpdk9; export TMPDIR=D:/p2p-ai-ci/tmpdk9
umask 077
B=/d/p2p-ai-ci
{
echo "== date $(date -u +%FT%TZ)"
IP=$(powershell -NoProfile -Command "(Get-NetIPConfiguration | Where-Object IPv4DefaultGateway | Select-Object -First 1).IPv4Address.IPAddress" | tr -d '\r ')
echo "LAN address class: $(echo "$IP" | cut -d. -f1-2).x.x"
rm -rf "$B/dk9nd"; mkdir "$B/dk9nd"; tar -xzf "$B/dk9-src-805747ec.tar.gz" -C "$B/dk9nd"
cd "$B/dk9/deploy/volunteer"
bash setup.sh --role gateway --public-host "$IP" 2>&1 | grep -E '^setup|^Done' | sed -E 's/(10|192\.168|172\.(1[6-9]|2[0-9]|3[01]))\.[0-9.]+/<lan>/g'
echo "== gateway setup exit ${PIPESTATUS[0]}"
GWD=$(pwd)
PIN=$(openssl x509 -in tls/server/tls.crt -outform DER | openssl dgst -sha256 | sed 's/^.*= *//')
cd "$B/dk9nd/deploy/volunteer"
COMPOSE_PROJECT_NAME=p2p-volnode bash setup.sh --role node --mock-ollama --gateway-url "https://$IP:8090" --gateway-on-lan \
   --pubkey-file "$GWD/gateway/gateway_public_key_hex" --ca-file "$GWD/gateway/ca.pem" --pin "$PIN" \
   --token-file "$GWD/secrets/enroll_token" 2>&1 | grep -E '^setup|^Done' | sed -E 's/(10|192\.168|172\.(1[6-9]|2[0-9]|3[01]))\.[0-9.]+/<lan>/g'
echo "== node setup exit ${PIPESTATUS[0]}"
COMPOSE_PROJECT_NAME=p2p-volnode docker compose ps --format '{{.Service}} {{.State}}'
(cd "$GWD" && docker compose ps --format '{{.Service}} {{.State}} {{.Health}}')
} > $B/logs/dk9-stacks.log 2>&1
echo done >> $B/logs/dk9-stacks.log
