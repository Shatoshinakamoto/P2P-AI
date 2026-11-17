#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

while IFS= read -r -d '' manifest; do
  dir="$(dirname "$manifest")"
  echo "==> Go lint: $dir"
  (cd "$dir" && test -z "$(gofmt -l .)" && go vet ./...)
done < <(find . -type d \( -name .git -o -name node_modules -o -name .venv \) -prune -o -name go.mod -type f -print0)

while IFS= read -r -d '' manifest; do
  echo "==> Rust lint: $manifest"
  cargo fmt --manifest-path "$manifest" --all -- --check
  cargo clippy --manifest-path "$manifest" --all-targets -- -D warnings
done < <(find . -type d \( -name .git -o -name node_modules -o -name target \) -prune -o -name Cargo.toml -type f -print0)

if [[ -f P2P-AI-Distributed/CPP/Makefile ]]; then make -C P2P-AI-Distributed/CPP all; fi
for project in P2P-AI-Nodes/Python; do  # the Python gateway was removed (ADR-030)
  if [[ -d "$project" ]]; then python3 -m compileall -q "$project"; fi
done
web="P2P-AI-Web/TypeScript"
if [[ -f "$web/package.json" ]]; then
  if [[ ! -d "$web/node_modules" ]]; then (cd "$web" && npm install --no-package-lock); fi
  (cd "$web" && npm run lint && npm run typecheck)
fi
# Control-plane schema: buf build + buf lint with the CLI version pinned in its package-lock.json.
# SECURITY: npm ci installs exactly the locked, integrity-checked packages; --ignore-scripts skips package
# install scripts, which buf does not need (supply chain, NIST SP 800-161, SLSA).
proto="protocol/control"  # moved from p2p-ai-model-network/protocol on 2026-11-12
if [[ -f "$proto/package.json" ]]; then
  echo "==> Protocol lint: $proto"
  (cd "$proto" && npm ci --ignore-scripts --no-audit --no-fund && npm run lint)
fi
echo "Lint checks completed for each implemented source manifest."
