#!/bin/bash
# PC run rs6: PR 493 rebased on main 83ba73f (#495, #496). The volunteer stack with the host Ollama and the auto
# profile (no --apply-ollama-settings, so the owner's Ollama settings are not touched): stack check, embeddings
# through the gateway (pool on, size standard, now read by the gateway from #496), then down and unload our models.
set -uo pipefail
export PATH=/usr/bin:/mingw64/bin:$PATH
mkdir -p /d/p2p-ai-ci/tmprs1; export TMPDIR=D:/p2p-ai-ci/tmprs1
mkdir -p /d/p2p-ai-ci/rs6 && tar -xzf /d/p2p-ai-ci/rs6-src-0f80b2eb.tar.gz -C /d/p2p-ai-ci/rs6
cd /d/p2p-ai-ci/rs6/deploy/volunteer
PY=$(command -v python3 || command -v python)
{
echo "== date $(date -u +%FT%TZ)"
echo "== loaded before: $(curl -s http://127.0.0.1:11434/api/ps | grep -o '"name":"[^"]*"' | tr '\n' ' ')"
bash setup.sh --force 2>&1 | grep -E '^setup|^Done'; echo "setup exit ${PIPESTATUS[0]}"
grep -E '^(P2P_HARDWARE_PROFILE|P2P_NODE_MODELS|GATEWAY_CONTEXT_POOL|GATEWAY_CONTEXT_POOL_SIZE|P2P_EMBED_MODEL)=' .env
echo "gateway env: $(docker compose exec -T gateway printenv GATEWAY_CONTEXT_POOL_SIZE 2>&1)"
docker compose ps --format '{{.Service}} {{.State}} {{.Health}}'
"$PY" -I ../../scripts/volunteer_stack_check.py --dir . --model qwen2.5-coder:7b --wait 300; echo "stack check exit $?"
"$PY" -I /d/p2p-ai-ci/rs5_embed.py .; echo "embed check exit $?"
echo "== down and unload"
docker compose down >/dev/null 2>&1; echo "down exit $?"
curl -s -o /dev/null -w "unload coder %{http_code}\n" -d '{"model":"qwen2.5-coder:7b","keep_alive":0}' http://127.0.0.1:11434/api/generate
curl -s -o /dev/null -w "unload embed %{http_code}\n" -d '{"model":"embeddinggemma:latest","input":"x","keep_alive":0}' http://127.0.0.1:11434/api/embed
sleep 3; echo "loaded after: $(curl -s http://127.0.0.1:11434/api/ps | grep -o '"name":"[^"]*"' | tr '\n' ' ')"
docker ps --format '{{.Names}}' | grep -c p2p-volunteer || true
} > /d/p2p-ai-ci/logs/rs6-stack.log 2>&1
echo done >> /d/p2p-ai-ci/logs/rs6-stack.log
