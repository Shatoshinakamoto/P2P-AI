#!/bin/bash
# PC run B: gateway-only stack (folder rs1gw) and a node-only stack (folder rs1nd, own Compose project name)
# joining it over the PC's LAN address, then node approval through the admin API and a chat through the gateway.
# SECURITY: the admin key and enrollment token are only read from files and passed as files; never echoed.
set -uo pipefail
export PATH=/usr/bin:/mingw64/bin:$PATH
mkdir -p /d/p2p-ai-ci/tmprs1; export TMPDIR=D:/p2p-ai-ci/tmprs1
umask 077
B=/d/p2p-ai-ci
PY=$(command -v python3 || command -v python || command -v py)
{
echo "== date $(date -u +%FT%TZ)"
IP=$(powershell -NoProfile -Command "(Get-NetIPConfiguration | Where-Object IPv4DefaultGateway | Select-Object -First 1).IPv4Address.IPAddress" | tr -d '\r ')
echo "LAN address class: $(echo "$IP" | cut -d. -f1-2).x.x"
for d in rs1gw rs1nd; do rm -rf "$B/$d"; mkdir "$B/$d"; tar -xzf "$B/rs1-src-3069a4af.tar.gz" -C "$B/$d"; done
echo "== gateway-only setup"
cd "$B/rs1gw/deploy/volunteer"
time bash setup.sh --role gateway --public-host "$IP"
echo "== gateway setup exit $?"
docker compose ps --format '{{.Service}} {{.Status}} {{.Ports}}'
grep -E '^(COMPOSE_PROFILES|P2P_NODE_SCALE|GATEWAY_NODE_BIND|GATEWAY_NODE_REQUIRE_APPROVAL|P2P_NODE_OLLAMA_URL)=' .env
GWD=$(pwd)
PIN=$(openssl x509 -in tls/server/tls.crt -outform DER | openssl dgst -sha256 | sed 's/^.*= *//')
echo "== node-only setup (project p2p-volnode)"
cd "$B/rs1nd/deploy/volunteer"
time COMPOSE_PROJECT_NAME=p2p-volnode bash setup.sh --role node --gateway-url "https://$IP:8090" --gateway-on-lan \
   --pubkey-file "$GWD/gateway/gateway_public_key_hex" --ca-file "$GWD/gateway/ca.pem" --pin "$PIN" \
   --token-file "$GWD/secrets/enroll_token" --models llama3.2:1b
echo "== node setup exit $?"
COMPOSE_PROJECT_NAME=p2p-volnode docker compose ps --format '{{.Service}} {{.Status}} {{.Ports}}'
cd "$GWD"
H=$(mktemp); printf 'Authorization: Bearer %s' "$(cat secrets/admin_key)" > "$H"
echo "== attached before approval"; sleep 10
curl -s --cacert tls/ca/ca.pem -H @"$H" https://127.0.0.1:8080/v1/admin/nodes/attached > "$TMPDIR/att.json"
"$PY" -I -c 'import json,sys;d=json.load(open(sys.argv[1]));print("approval_required",d["approval_required"]);[print(n["peer_id"][:8],n["node_name"],"approved",n.get("approved"),"routed",n["routed"],n["models"]) for n in d["nodes"]]' "$TMPDIR/att.json"
PEER=$("$PY" -I -c 'import json,sys;print(json.load(open(sys.argv[1]))["nodes"][0]["peer_id"])' "$TMPDIR/att.json")
echo "== approve"
curl -s -o /dev/null -w '%{http_code}\n' --cacert tls/ca/ca.pem -H @"$H" -H 'Content-Type: application/json' \
   -d "{\"peer_id\":\"$PEER\"}" https://127.0.0.1:8080/v1/admin/nodes/approve
rm -f "$H"
echo "== stack check through the gateway"
"$PY" -I ../../scripts/volunteer_stack_check.py --dir . --model llama3.2:1b
echo "== stack check exit $?"
echo "== node port listens on"; netstat -an | grep -E ':8090 .*LISTEN' | sed -E 's/(10|192\.168|172\.(1[6-9]|2[0-9]|3[01]))\.[0-9.]+/<lan>/g' | sort -u
} > $B/logs/rs1-b.log 2>&1
echo done >> $B/logs/rs1-b.log
