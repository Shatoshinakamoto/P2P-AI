#!/usr/bin/env bash
# TandemForge A3 static checks: ruff on the backend, tsc and eslint on the desktop app, npm audit gate.
set -uo pipefail
fail=0
cd packages/python || exit 2
echo "== ruff check"; /tmp/claude-0/tfvenv/bin/ruff check . || fail=$((fail+1))
echo "== ruff format --check (changed files; scripts/bench.py is unformatted on main already)"; /tmp/claude-0/tfvenv/bin/ruff format --check src/tandemforge/p2pai_accounts.py src/tandemforge/p2pai_connections.py src/tandemforge/p2pai_missions.py src/tandemforge/api/p2pai_connections_routes.py tests/test_p2pai_accounts.py || fail=$((fail+1))
cd ../../apps/desktop || exit 2
echo "== tsc"; npx tsc --noEmit -p . || fail=$((fail+1))
echo "== eslint (new and changed files, errors fail)"; npx eslint src/components/AccountsPanel.tsx src/pages/Gateways.tsx src/api.ts src/lib/locales/gateways.ts || fail=$((fail+1))
echo "== npm audit (high+)"; npm audit --audit-level=high || fail=$((fail+1))
echo "failed checks: $fail"; exit $fail
