#!/bin/bash
# PC run A, part 2: functional check through the gateway, then container list, then stop the stack.
set -uo pipefail
export PATH=/usr/bin:/mingw64/bin:$PATH
export TMPDIR=D:/p2p-ai-ci/tmprs1
cd /d/p2p-ai-ci/rs1/deploy/volunteer
PY=$(command -v python3 || command -v python || command -v py)
{
echo "== containers"
docker compose ps --format '{{.Service}} {{.Status}}'
echo "== bundled ollama container present?"; docker compose ps --format '{{.Service}}' | grep -x ollama || echo "no (host Ollama in use)"
echo "== .env Ollama lines"; grep -E '^(COMPOSE_PROFILES|P2P_NODE_OLLAMA_URL|P2P_NODE_SCALE|GUARD_)' .env
echo "== stack check"
"$PY" -I ../../scripts/volunteer_stack_check.py --dir . --model llama3.2:1b
echo "== stack check exit $?"
echo "== host Ollama saw the model loaded"; curl -s http://127.0.0.1:11434/api/ps; echo
echo "== down"; docker compose down; echo "== down exit $?"
docker compose ps -a --format '{{.Name}}'
docker volume ls --format '{{.Name}}' | grep -x bench-ollama-models || echo "bench volume missing"
} > /d/p2p-ai-ci/logs/rs1-a2.log 2>&1
echo done >> /d/p2p-ai-ci/logs/rs1-a2.log
