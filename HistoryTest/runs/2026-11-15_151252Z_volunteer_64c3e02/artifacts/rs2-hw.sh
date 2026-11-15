#!/bin/bash
# PC run: hardware profile. (1) auto detection with --no-start; (2) a real start with --hardware gpu-small on the
# host Ollama, the chat check, and the context the host Ollama loaded the model with; (3) docker compose down
# (volumes kept); qwen2.5-coder:7b is unloaded again only if this run loaded it.
set -uo pipefail
export PATH=/usr/bin:/mingw64/bin:$PATH
mkdir -p /d/p2p-ai-ci/tmprs1; export TMPDIR=D:/p2p-ai-ci/tmprs1
B=/d/p2p-ai-ci
PY=$(command -v python3 || command -v python)
{
echo "== date $(date -u +%FT%TZ)"
rm -rf "$B/rs2"; mkdir "$B/rs2"; tar -xzf "$B/rs2-src-64c3e02a.tar.gz" -C "$B/rs2"; cd "$B/rs2/deploy/volunteer"
before=$(curl -s http://127.0.0.1:11434/api/ps); echo "loaded before: $(echo "$before" | grep -o '"name":"[^"]*"' | tr '\n' ' ')"
echo "== (1) auto, --no-start"
bash setup.sh --no-start | grep -E '^setup: (hardware|your own|  \(or|WARNING)'
grep -E '^(P2P_HARDWARE_PROFILE|P2P_NODE_MODELS|P2P_HOST_OLLAMA_NUM_CTX|GATEWAY_CONTEXT_POOL|P2P_EMBED_MODEL)=' .env
echo "== (2) gpu-small, real start"
bash setup.sh --force --hardware gpu-small 2>&1 | grep -E '^setup|^Done'
echo "setup exit ${PIPESTATUS[0]}"
grep -E '^(P2P_HARDWARE_PROFILE|P2P_NODE_MODELS|P2P_HOST_OLLAMA_NUM_CTX)=' .env
docker compose exec -T ollama-guard env | grep -E '^GUARD_NUM_CTX='
"$PY" -I ../../scripts/volunteer_stack_check.py --dir . --model qwen2.5-coder:7b --wait 300; echo "stack check exit $?"
echo "== host Ollama: context of the loaded model"
curl -s http://127.0.0.1:11434/api/ps | "$PY" -I -c 'import json,sys;[print(m["name"],"context_length",m.get("context_length")) for m in json.load(sys.stdin)["models"]]'
echo "== (3) down (volumes kept)"; docker compose down >/dev/null 2>&1; echo "down exit $?"
case "$before" in *'"qwen2.5-coder:7b"'*) echo "qwen2.5-coder:7b was loaded before: left loaded" ;; *) curl -s -o /dev/null -w 'unload qwen2.5-coder:7b %{http_code}\n' -d '{"model":"qwen2.5-coder:7b","keep_alive":0}' http://127.0.0.1:11434/api/generate ;; esac
docker volume ls --format '{{.Name}}' | grep -x bench-ollama-models
} > $B/logs/rs2-hw.log 2>&1
echo done >> $B/logs/rs2-hw.log
