#!/usr/bin/env bash
# Debug only: run layout A alone and follow the gateway and node logs while it runs.
set -uo pipefail
S=/tmp/claude-0/-home-user/4c63adef-992b-5906-8990-c40bb4a46ce9/scratchpad
cd /home/user/P2P-AI
bash scripts/volunteer_compare.sh --replace --out $S/dbgA/out --layouts A --seq 20 --duration 20 > $S/dbgA/compare.log 2>&1 &
pid=$!
gw=""; nd=""
for _ in $(seq 1 120); do
  [ -z "$gw" ] && gw="$(docker ps -q --filter label=com.docker.compose.project=p2p-cmp-gw --filter label=com.docker.compose.service=gateway)" && [ -n "$gw" ] && (docker logs -f "$gw" > $S/dbgA/gateway.log 2>&1 &)
  [ -z "$nd" ] && nd="$(docker ps -q --filter label=com.docker.compose.project=p2p-peer-node --filter label=com.docker.compose.service=p2p-node)" && [ -n "$nd" ] && (docker logs -f "$nd" > $S/dbgA/node.log 2>&1 &)
  [ -n "$gw" ] && [ -n "$nd" ] && break
  sleep 1
done
wait $pid; echo "compare exit=$?"
