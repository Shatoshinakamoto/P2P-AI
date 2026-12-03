#!/usr/bin/env bash
# ADR-032 phase 3 checks in P2P-AI-Private: dependency audit, registry tests, then the local master run.
set -euo pipefail
priv="$1"; pub="$2"
cd "$priv/master"
scripts/sync_protocol.sh "$pub"
cd registry
npm ci --no-audit --no-fund
echo "== npm audit"; npm audit --audit-level=low
echo "== registry tests"; npm test 2>&1 | grep -E '^(not )?ok |^# (tests|pass|fail)'
cd "$priv"
echo "== local master run"; python3 -I master/local/master_local.py --p2p-ai "$pub"
