#!/bin/bash
# PC run dk10: a gateway-only stack (D:\p2p-ai-ci\dk10, project p2p-volunteer) so the desktop app can list, make and
# delete API keys against a real gateway. No node, no Ollama. Taken down by dk10-down.sh.
# SECURITY: the admin key is never echoed (CWE-532).
set -uo pipefail
export PATH=/usr/bin:/mingw64/bin:$PATH
mkdir -p /d/p2p-ai-ci/tmpdk10; export TMPDIR=D:/p2p-ai-ci/tmpdk10
umask 077
B=/d/p2p-ai-ci
{
echo "== date $(date -u +%FT%TZ)"
cd "$B/dk10/deploy/volunteer"
bash setup.sh --role gateway --public-host 127.0.0.1 2>&1 | grep -E '^setup|^Done'
echo "== gateway setup exit ${PIPESTATUS[0]}"
docker compose ps --format '{{.Service}} {{.State}} {{.Health}}'
} > $B/logs/dk10-stack.log 2>&1
echo done >> $B/logs/dk10-stack.log
