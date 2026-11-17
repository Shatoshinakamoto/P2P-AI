#!/usr/bin/env bash
# dk21: a little real traffic for the node's activity list: one API key, two chat requests, one bad request.
# Run in Git Bash from deploy/volunteer. The admin key is read from secrets/ and never printed (CWE-532).
set -euo pipefail
cd /d/p2p-ai-ci/dk21/src/deploy/volunteer
c=(curl -sS --ssl-no-revoke --cacert tls/ca/ca.pem -m 120)
key_json="$("${c[@]}" -H "Authorization: Bearer $(cat secrets/admin_key)" -H 'Content-Type: application/json' -d '{"name":"dk21"}' https://127.0.0.1:8080/v1/admin/keys)"
key="$(printf '%s' "$key_json" | sed -n 's/.*"key":"\([^"]*\)".*/\1/p')"
[ -n "$key" ] || { echo "no key made"; exit 1; }
echo "key made"
for q in "Say hello in three words." "What is 2+2? Answer with one number."; do
  "${c[@]}" -H "Authorization: Bearer $key" -H 'Content-Type: application/json' \
    -d "{\"model\":\"llama3.2:1b\",\"messages\":[{\"role\":\"user\",\"content\":\"$q\"}],\"max_tokens\":20}" \
    https://127.0.0.1:8080/v1/chat/completions | head -c 400; echo
done
# A model this node does not serve: the gateway or the node refuses it.
"${c[@]}" -H "Authorization: Bearer $key" -H 'Content-Type: application/json' \
  -d '{"model":"not-a-model:1b","messages":[{"role":"user","content":"x"}]}' https://127.0.0.1:8080/v1/chat/completions | head -c 300; echo
# The node's own activity list, as the app reads it.
docker compose exec -T p2p-node wget -q -T 5 -O - "http://127.0.0.1:8081/activity?limit=20"; echo
echo traffic-done
