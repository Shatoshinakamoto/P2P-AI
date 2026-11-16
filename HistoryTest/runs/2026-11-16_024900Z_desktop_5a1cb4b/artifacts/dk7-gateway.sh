#!/bin/bash
# PC run dk7: a gateway-only volunteer setup (Compose project p2p-volunteer, folder D:\p2p-ai-ci\dk7) so the desktop
# app can write a join file from a real gateway folder. No Ollama, no node here. Taken down by dk7-down.sh.
set -uo pipefail
export PATH=/usr/bin:/mingw64/bin:$PATH
mkdir -p /d/p2p-ai-ci/tmpdk7; export TMPDIR=D:/p2p-ai-ci/tmpdk7
cd /d/p2p-ai-ci/dk7/deploy/volunteer
{
echo "== date $(date -u +%FT%TZ)"
bash setup.sh --role gateway --public-host gw7.example.test 2>&1 | grep -vE 'token|admin_key' | tail -25; echo "setup exit ${PIPESTATUS[0]}"
grep -E '^(P2P_GATEWAY_ID|P2P_PUBLIC_HOST|P2P_NODE_SCALE)=' .env
ls -l gateway/ tls/server/tls.crt secrets/ 2>&1 | awk '{print $1, $5, $NF}'
docker compose ps --format '{{.Service}} {{.State}} {{.Health}}'
} > /d/p2p-ai-ci/logs/dk7-gateway.log 2>&1
echo done >> /d/p2p-ai-ci/logs/dk7-gateway.log
