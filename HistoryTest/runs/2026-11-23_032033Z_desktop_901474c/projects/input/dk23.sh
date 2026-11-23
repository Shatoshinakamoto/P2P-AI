#!/usr/bin/env bash
# dk23: live check of the desktop Files and history page against a real volunteer stack from main 901474c0.
# Sets up role both with --dev-tools on the host Ollama (qwen2.5-coder:7b), runs dk23_drive.py (a real agent run that
# changes project files, write calls auto-approved on this throw-away stack: INSECURE - DEV ONLY), then reads the
# node's file history exactly as the app does (file_history: docker compose exec -T p2p-node wget ...). The output is
# parsed in the cloud by core file_history.rs. Takes the stack down at the end so Docker is free again.
# SECURITY: no secret is printed; the admin key is read from secrets/ by the driver and never echoed.
set -uo pipefail
cd /d/p2p-ai-ci || exit 1
OUT=/d/p2p-ai-ci/logs/dk23
mkdir -p "$OUT" dk23/src
echo "== date $(date -u +%FT%TZ)"
sha256sum dk23-src-901474c0.tar.gz dk23_drive.py
# Port 8080 may be the owner's own stack: stop before touching anything if it is taken.
if netstat -ano | grep -E 'LISTENING' | grep -qE '[:.]8080 '; then echo "port 8080 is in use; not starting"; docker ps --format '{{.Names}} {{.Ports}}'; echo dk23-done; exit 3; fi
docker ps --format '{{.Names}} {{.Ports}}'
tar -xzf dk23-src-901474c0.tar.gz -C dk23/src && echo extracted
cd dk23/src/deploy/volunteer || exit 1
bash setup.sh --role both --ollama host --models qwen2.5-coder:7b --dev-tools
echo "setup-exit $?"
docker compose -p p2p-volunteer ps --format '{{.Service}} {{.State}} {{.Status}}'
grep -E '^(COMPOSE_PROFILES|GATEWAY_WORKSPACE_SYNC|GATEWAY_WORKSPACE_TOOLS|GATEWAY_AGENT_RUNS)=' .env
PY=python; command -v python >/dev/null 2>&1 || PY=py
"$PY" /d/p2p-ai-ci/dk23_drive.py https://localhost:8080 gateway/ca.pem secrets/admin_key qwen2.5-coder:7b > "$OUT/drive.out" 2>&1
echo "drive-exit $?"
copy=$(grep -E '^COPY prj-[0-9a-f]{32}$' "$OUT/drive.out" | head -1 | cut -d' ' -f2)
echo "copy $copy"
docker compose -p p2p-volunteer exec -T p2p-node wget -q -T 5 -O - http://127.0.0.1:8081/changes > "$OUT/copies.json" 2> "$OUT/copies.err"
echo "copies exit $?"
if [ -n "$copy" ]; then
  docker compose -p p2p-volunteer exec -T p2p-node wget -q -T 5 -O - "http://127.0.0.1:8081/changes?workspace=$copy&limit=500" > "$OUT/changes.json" 2> "$OUT/changes.err"
  echo "changes exit $?"
fi
# A bad id must be refused (400): wget exits non-zero.
docker compose -p p2p-volunteer exec -T p2p-node wget -q -T 5 -O - "http://127.0.0.1:8081/changes?workspace=../x" > "$OUT/bad.out" 2>&1
echo "bad-id exit $?"
docker compose -p p2p-volunteer logs --no-color --tail 400 p2p-node > "$OUT/node.log" 2>&1
docker compose -p p2p-volunteer logs --no-color --tail 400 gateway > "$OUT/gateway.log" 2>&1
docker compose -p p2p-volunteer down
echo "down-exit $?"
docker ps --format '{{.Names}}'
echo dk23-done
