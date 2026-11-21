#!/usr/bin/env bash
# Static checks for TandemForge R3 + R5 (run from the repository root).
set -euo pipefail
echo "== tsc"; (cd apps/desktop && npx tsc --noEmit -p . && echo ok)
echo "== eslint (errors fail)"; (cd apps/desktop && npx eslint src --ext .ts,.tsx --quiet && echo ok)
echo "== ruff"; (cd packages/python && ruff check . && echo ok)
echo "== npm audit gate"; python3 scripts/npm_audit_gate.py apps/desktop
