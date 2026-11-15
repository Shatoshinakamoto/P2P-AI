#!/bin/bash
# After setup.ps1 started the stack: the printed curl hint (with --ssl-no-revoke) works, the stack check, then
# docker compose down WITHOUT -v (volumes kept).
set -uo pipefail
export PATH=/usr/bin:/mingw64/bin:$PATH
cd /d/p2p-ai-ci/rs1/deploy/volunteer
PY=$(command -v python3 || command -v python)
{
echo "== curl hint: make a key (status only, key not printed)"
H=$(mktemp); printf 'Authorization: Bearer %s' "$(cat secrets/admin_key)" > "$H"
curl -s --ssl-no-revoke --cacert tls/ca/ca.pem -H @"$H" -H 'Content-Type: application/json' -d '{"name":"hint-check"}' \
  -o "$TMPDIR/k.json" -w 'status %{http_code}\n' https://127.0.0.1:8080/v1/admin/keys
"$PY" -I -c 'import json,sys;d=json.load(open(sys.argv[1]));print("key id present:", bool(d.get("id") or d.get("key_id")))' "$TMPDIR/k.json"
rm -f "$H" "$TMPDIR/k.json"
echo "== same call without --ssl-no-revoke"
curl -s --cacert tls/ca/ca.pem -o /dev/null -w 'status %{http_code}\n' https://127.0.0.1:8080/v1/status; echo "curl exit $?"
echo "== stack check"; "$PY" -I ../../scripts/volunteer_stack_check.py --dir . --model llama3.2:1b; echo "stack check exit $?"
echo "== down (keeps volumes)"; docker compose down 2>&1 | grep -c Removed; echo "down exit ${PIPESTATUS[0]}"
docker volume ls --format '{{.Name}}' | grep -E '^p2p-volunteer_|^bench-ollama-models$'
} > /d/p2p-ai-ci/logs/rs1-ps1-check.log 2>&1
