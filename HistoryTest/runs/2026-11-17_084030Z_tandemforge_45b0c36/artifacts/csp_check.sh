#!/usr/bin/env bash
# Starts the TandemForge backend serving the built UI, walks every page under its CSP, runs the negative control.
set -euo pipefail
TF="$1"; PY="$2"; HERE="$(cd "$(dirname "$0")" && pwd)"
DATA="$(mktemp -d)"
cd "$TF/packages/python"
PYTHONPATH=src TANDEMFORGE_FRONTEND_DIST="$TF/apps/desktop/dist" TANDEMFORGE_DB="$DATA/o.db" TANDEMFORGE_LOG_DIR="$DATA" \
  "$PY" server.py > "$DATA/server.log" 2>&1 &
SRV=$!; trap 'kill "$SRV" 2>/dev/null || true; rm -rf "$DATA"' EXIT
for _ in $(seq 40); do curl -sf -o /dev/null http://127.0.0.1:8000/api/health && break; sleep 0.5; done
echo "CSP header: $(curl -sI http://127.0.0.1:8000/ | grep -i content-security-policy)"
cd "$HERE"
node walk.js http://127.0.0.1:8000 / /approvals /auto-improve /auto-train /autopilot /chat /clusters /diagnostics /gateways /mcp /models /p2p-ai /projects /rooms /settings /tasks /workspaces
node control.js http://127.0.0.1:8000
echo "passed: 2 (walk, control)"
