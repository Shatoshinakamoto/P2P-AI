#!/usr/bin/env bash
# The Compose master hub believes CF-Connecting-IP only from the tunnel's fixed address (GATEWAY_TRUSTED_PROXIES),
# then the local run against the containers. Test clients are throwaway curl containers on the master network.
set -euo pipefail
priv="$1"; pub="$2"
cd "$priv"
C=(docker compose -f deploy/compose.yml -f deploy/compose.local.yml --profile stuns)
"${C[@]}" down -v >/dev/null 2>&1 || true
"${C[@]}" up -d --build --wait 2>&1 | tail -n 2
curl_img="curlimages/curl:8.17.0"
probe() { # probe IP HEADER-VALUE MARK: GET /health from IP with CF-Connecting-IP, tagged by a unique path query
  docker run --rm --network p2p-master_master --ip "$1" -v "$priv/deploy/secrets/origin-ca.pem:/ca.pem:ro" "$curl_img" \
    -s -o /dev/null -w "%{http_code}" --cacert /ca.pem --resolve "hub:8080:$(docker inspect p2p-master-hub-1 --format '{{(index .NetworkSettings.Networks "p2p-master_master").IPAddress}}')" \
    -H "CF-Connecting-IP: $2" "https://hub:8080/v1/models?probe=$3"
  echo
}
probe [REDACTED:private-ip] 203.0.113.77 trusted
probe [REDACTED:private-ip] 203.0.113.88 spoof
sleep 1
logs="$("${C[@]}" logs --no-color hub)"
echo "$logs" | grep -E "path=/v1/models" | sed 's/request_id=[^ ]*//' | tail -n 4
echo "$logs" | grep -q "client_ip=203.0.113.77" && echo "ok: from the tunnel address the forwarded client is used" || { echo "FAIL: trusted proxy"; exit 1; }
echo "$logs" | grep -q "client_ip=203.0.113.88" && { echo "FAIL: a spoofed header from another address was believed"; exit 1; } || echo "ok: from any other address the header is ignored"
echo "$logs" | grep -q "client_ip=[REDACTED:private-ip]" && echo "ok: the spoofing container is logged with its own address" || { echo "FAIL: own address"; exit 1; }
echo "== local run against the containers"; python3 -I master/local/master_local.py --compose --p2p-ai "$pub"
"${C[@]}" down -v >/dev/null 2>&1
