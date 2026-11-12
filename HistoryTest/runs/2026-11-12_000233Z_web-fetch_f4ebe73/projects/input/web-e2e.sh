#!/bin/sh
# Real-stack check of web_fetch in the cloud container (TEST ONLY). Usage: web-e2e.sh MODE (docs|open)
# Runs: up (prebuilt images), the web-e2e check, a log check that the gateway never logged an address, down -v.
set -eu
MODE="${1:-docs}"
SP="${WEB_E2E_DIR:?}"
export NODE_LANG=go P2P_NODE_WEB_SOCKET=/run/p2p-web/web.sock GATEWAY_NET_TOOLS=admin \
  GATEWAY_WORKSPACE_SYNC=true GATEWAY_WORKSPACE_TOOLS=true GATEWAY_AGENT_RUNS=true P2P_EGRESS_MODE="$MODE"
if [ "$MODE" = open ]; then export SMOKE_WEB_PRIVATE_URL=https://192.168.1.1.nip.io/; fi
C="docker compose -p p2pwebe2e -f deploy/compose.yml -f $SP/cloud-ca.override.yml --env-file ${WEB_E2E_ENV:?}"
rc=0
$C --profile web up --wait --wait-timeout 180 || rc=$?
if [ "$rc" = 0 ]; then
  $C --profile web --profile webtest run --rm web-e2e || rc=$?
  n=$($C logs gateway 2>&1 | grep -c -e 'docs.python.org' -e 'example.com' -e 'nip.io' || true)
  echo "gateway log lines naming a fetched host: $n (want 0)"
  [ "$n" = 0 ] || rc=1
  echo "--- web runner log (hosts only, never paths)"; $C logs --no-log-prefix web 2>&1 | tail -n 12
else
  $C --profile web ps -a; $C --profile web logs --tail 40
fi
$C --profile web --profile webtest down -v >/dev/null 2>&1 || true
exit "$rc"
