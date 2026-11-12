#!/usr/bin/env bash
# Checks that the parts moved out of p2p-ai-model-network still work at their new paths (cleanup thread, 2026-11-12).
# 1) control.proto: buf build + lint at protocol/control, and buf breaking against main's copy at the old path.
# 2) scripts/peer-agent.mjs: argument refusals, and one heartbeat to a local receiver on 127.0.0.1.
# 3) No live file still points at the removed paths (history records excepted).
# SECURITY: loopback only; a throw-away test token; the receiver accepts one request and exits.
set -euo pipefail
root="${1:?repo root}"; base="${2:?main commit before the move}"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
pass=0; fail=0
ok()  { echo "PASS $1"; pass=$((pass+1)); }
bad() { echo "FAIL $1"; fail=$((fail+1)); }
cd "$root/protocol/control"
npm ci --ignore-scripts --no-audit --no-fund >/dev/null 2>&1 && ok "npm ci (pinned buf)" || bad "npm ci"
npm run --silent lint && ok "buf build + buf lint at protocol/control" || bad "buf lint"
npx --no-install buf breaking --against "../../.git#ref=$base,subdir=p2p-ai-model-network/protocol" \
  && ok "buf breaking vs main's copy at the old path: no change" || bad "buf breaking"
cd "$root"
node --check scripts/peer-agent.mjs && ok "peer agent parses" || bad "peer agent parse"
set +e
node scripts/peer-agent.mjs >/dev/null 2>&1; rc=$?
[[ $rc == 2 ]] && ok "peer agent: no args -> exit 2" || bad "peer agent no args rc=$rc"
node scripts/peer-agent.mjs --gateway http://example.com --token x >/dev/null 2>&1; rc=$?
[[ $rc == 2 ]] && ok "peer agent: plain HTTP to a remote host refused (exit 2)" || bad "peer agent http rc=$rc"
set -e
portfile="$(mktemp)"
python3 -I "$here/heartbeat_receiver.py" "$portfile" & rpid=$!
for _ in $(seq 50); do [[ -s "$portfile" ]] && break; sleep 0.1; done
port="$(cat "$portfile")"
P2P_PEER_TOKEN="[REDACTED:secret]" OLLAMA_URL="http://127.0.0.1:9" \
  timeout 15 node scripts/peer-agent.mjs --gateway "http://127.0.0.1:$port" --interval 5 > "$portfile.agent" 2>&1 & apid=$!
if wait "$rpid"; then ok "peer agent: heartbeat received with bearer token and expected fields"; else bad "heartbeat receiver"; fi
kill "$apid" 2>/dev/null || true; wait "$apid" 2>/dev/null || true
grep -q "heartbeat ok" "$portfile.agent" && ok "peer agent printed 'heartbeat ok'" || bad "agent output: $(cat "$portfile.agent")"
grep -q "p2p_peer_test" "$portfile.agent" && bad "agent printed the token" || ok "agent did not print the token"
rm -f "$portfile" "$portfile.agent"
left="$(git grep -l -e 'p2p-ai-model-network/protocol' -e 'p2p-ai-model-network/cli' -e 'p2p-ai-model-network/database' -- . \
  ':!HistoryTest' ':!docs/CHANGELOG.md' ':!docs/SECURITY-LOG.md' ':!docs/history' | sort | tr '\n' ' ')"
echo "files that still name an old path (each must be a dated 'moved from' note or protected web source): $left"
[[ -d p2p-ai-model-network ]] && bad "old folder still present" || ok "old folder removed"
for f in FINAL_SUMMARY.md integration_out.txt setup-p2p-network.sh test_integration.py; do
  [[ -e "$f" ]] && bad "$f still present" || ok "$f removed"
done
echo "passed: $pass failed: $fail"
[[ $fail == 0 ]]
