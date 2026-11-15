#!/bin/bash
# PC run rs5 (rerun after the rs4 name fix; Pheonix said yes 2026-11-15 15:23Z): --apply-ollama-settings on the real Ollama and the gpu-large embedding
# model. Steps: record the Ollama's state; pull embeddinggemma; setup --force --apply-ollama-settings (auto profile);
# check the user settings, the restart and Ollama's own config line; stack check and an embedding through the gateway;
# docker compose down and unload our models; setup --force --no-start without the option (restore); check again.
set -uo pipefail
export PATH=/usr/bin:/mingw64/bin:$PATH
mkdir -p /d/p2p-ai-ci/tmprs1; export TMPDIR=D:/p2p-ai-ci/tmprs1
cd /d/p2p-ai-ci/rs5/deploy/volunteer
PY=$(command -v python3 || command -v python)
ps1() { powershell.exe -NoProfile -NonInteractive -Command "$1" 2>&1 | tr -d '\r'; }
state() {
  ps1 'foreach ($n in "OLLAMA_NUM_PARALLEL","OLLAMA_FLASH_ATTENTION","OLLAMA_KV_CACHE_TYPE") { "{0}: user=[{1}] machine=[{2}]" -f $n, [Environment]::GetEnvironmentVariable($n,"User"), [Environment]::GetEnvironmentVariable($n,"Machine") }; $p = Get-Process -Name ollama -ErrorAction SilentlyContinue | Select-Object -First 1; "ollama serve started: " + $(if ($p) { $p.StartTime.ToUniversalTime().ToString("s") + "Z" } else { "NOT RUNNING" })'
  # Ollama prints its settings once at start ("server config"); keep only the three keys.
  ps1 '$l = Get-Content (Join-Path $env:LOCALAPPDATA "Ollama\server.log") -ErrorAction SilentlyContinue | Select-String "server config" | Select-Object -Last 1; if ($l) { ([regex]::Matches($l.Line, "OLLAMA_(NUM_PARALLEL|FLASH_ATTENTION|KV_CACHE_TYPE|KEEP_ALIVE|MAX_LOADED_MODELS):[^ \]]*") | ForEach-Object { $_.Value }) -join " " } else { "no server config line" }'
  echo "saved file: $( [ -f host-ollama-settings.saved ] && tr '\n' ' ' < host-ollama-settings.saved || echo none)"
}
{
echo "== date $(date -u +%FT%TZ)"
echo "== before"; state; curl -s http://127.0.0.1:11434/api/ps | grep -o '"name":"[^"]*"' | tr '\n' ' '; echo
echo "== embeddinggemma present: $(curl -s http://127.0.0.1:11434/api/tags | grep -o "\"embeddinggemma:latest\"" | head -n1)"
echo "== setup --force --apply-ollama-settings (auto)"
bash setup.sh --force --apply-ollama-settings 2>&1 | grep -E '^setup|^Done'; echo "setup exit ${PIPESTATUS[0]}"
echo "== after apply"; state
grep -E '^(P2P_HARDWARE_PROFILE|P2P_NODE_MODELS|P2P_HOST_OLLAMA_NUM_CTX|GATEWAY_CONTEXT_POOL|P2P_EMBED_MODEL)=' .env
grep -E "^GATEWAY_CONTEXT_POOL_SIZE=" .env
"$PY" -I ../../scripts/volunteer_stack_check.py --dir . --model qwen2.5-coder:7b --wait 300; echo "stack check exit $?"
"$PY" -I /d/p2p-ai-ci/rs5_embed.py .; echo "embed check exit $?"
curl -s http://127.0.0.1:11434/api/ps | "$PY" -I -c "import json,sys;print(\"ps\",[m[\"name\"] for m in json.load(sys.stdin)[\"models\"]])"
curl -s http://127.0.0.1:11434/api/ps | "$PY" -I -c 'import json,sys;[print("loaded",m["name"],"context_length",m.get("context_length")) for m in json.load(sys.stdin)["models"]]'
echo "== down and unload"
docker compose down >/dev/null 2>&1; echo "down exit $?"
for m in qwen2.5-coder:7b embeddinggemma; do curl -s -o /dev/null -w "unload $m %{http_code}\n" -d "{\"model\":\"$m\",\"keep_alive\":0}" http://127.0.0.1:11434/api/generate; done
curl -s -o /dev/null -w "unload embed %{http_code}\n" -d '{"model":"embeddinggemma","input":"x","keep_alive":0}' http://127.0.0.1:11434/api/embed
sleep 3; curl -s http://127.0.0.1:11434/api/ps | grep -o '"name":"[^"]*"' | tr '\n' ' '; echo
echo "== restore: setup --force --no-start without the option"
bash setup.sh --force --no-start 2>&1 | grep -E '^setup'; echo "setup exit ${PIPESTATUS[0]}"
echo "== after restore"; state
docker volume ls --format '{{.Name}}' | grep -x bench-ollama-models
} > /d/p2p-ai-ci/logs/rs5-apply.log 2>&1
echo done >> /d/p2p-ai-ci/logs/rs5-apply.log
