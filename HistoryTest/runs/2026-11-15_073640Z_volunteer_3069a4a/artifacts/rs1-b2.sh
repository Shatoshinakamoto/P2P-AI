#!/bin/bash
# PC run B, part 2: approve the joined node with Python (Git Bash curl uses Schannel, which refuses the local CA
# because it has no revocation list), then the chat check through the gateway.
set -uo pipefail
export PATH=/usr/bin:/mingw64/bin:$PATH; export TMPDIR=D:/p2p-ai-ci/tmprs1
PY=$(command -v python3 || command -v python || command -v py)
cd /d/p2p-ai-ci/rs1gw/deploy/volunteer
{
echo "== date $(date -u +%FT%TZ)"
"$PY" -I /d/p2p-ai-ci/rs1_approve.py .; echo "== approve exit $?"
sleep 6
"$PY" -I ../../scripts/volunteer_stack_check.py --dir . --model llama3.2:1b; echo "== stack check exit $?"
echo "== node port listens on"; netstat -an | grep -E ':8090 .*LISTEN' | sort -u
echo "== node logs (attach lines)"; (cd /d/p2p-ai-ci/rs1nd/deploy/volunteer && COMPOSE_PROJECT_NAME=p2p-volnode docker compose logs --no-color p2p-node 2>&1 | grep -iE 'attach|approv|connect|enrol' | sed -E 's/192\.168\.[0-9]+\.[0-9]+/<lan>/g' | tail -15)
} > /d/p2p-ai-ci/logs/rs1-b2.log 2>&1
echo done >> /d/p2p-ai-ci/logs/rs1-b2.log
