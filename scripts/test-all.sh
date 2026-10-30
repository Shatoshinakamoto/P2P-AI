#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

while IFS= read -r -d '' manifest; do
  dir="$(dirname "$manifest")"
  echo "==> Go tests: $dir"
  (cd "$dir" && go test ./...)
done < <(find . -type d \( -name .git -o -name node_modules -o -name .venv \) -prune -o -name go.mod -type f -print0)

while IFS= read -r -d '' manifest; do
  echo "==> Rust tests: $manifest"
  cargo test --manifest-path "$manifest" --all-targets
done < <(find . -type d \( -name .git -o -name node_modules -o -name target \) -prune -o -name Cargo.toml -type f -print0)

if [[ -f distributed-ai-model-network/Makefile ]]; then
  make -C distributed-ai-model-network test smoke
fi

python_tests="$(find P2P-AI-Nodes P2P-AI-Gateways -type f \( -name 'test_*.py' -o -name '*_test.py' \) -print)"
if [[ -n "$python_tests" ]]; then
  command -v pytest >/dev/null || { echo "pytest is required for Python test files." >&2; exit 1; }
  while IFS= read -r test_file; do pytest -q "$(dirname "$test_file")"; done <<< "$python_tests"
else
  echo "No Python unit-test files found; sources are syntax-checked during build."
fi

web="p2p-ai-model-network/web"
if [[ -f "$web/package.json" ]]; then
  if [[ ! -d "$web/node_modules" ]]; then (cd "$web" && npm install --no-package-lock); fi
  (cd "$web" && npm run typecheck)
fi
if [[ "${1:-}" == "--integration" ]]; then python3 test_integration.py; fi
echo "Tests completed for each implemented source manifest."
