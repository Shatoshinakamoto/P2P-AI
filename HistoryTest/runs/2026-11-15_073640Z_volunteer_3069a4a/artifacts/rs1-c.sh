#!/bin/bash
# PC run teardown: stop both stacks of run B (never touches other projects' volumes).
set -uo pipefail
export PATH=/usr/bin:/mingw64/bin:$PATH
{
cd /d/p2p-ai-ci/rs1nd/deploy/volunteer && COMPOSE_PROJECT_NAME=p2p-volnode docker compose down -v; echo "node down $?"
cd /d/p2p-ai-ci/rs1gw/deploy/volunteer && docker compose down -v; echo "gateway down $?"
docker ps -a --format '{{.Names}}' | grep -E 'p2p-vol' || echo "no p2p-vol containers left"
docker volume ls --format '{{.Name}}' | grep -x bench-ollama-models || echo "bench volume missing"
} > /d/p2p-ai-ci/logs/rs1-c.log 2>&1
