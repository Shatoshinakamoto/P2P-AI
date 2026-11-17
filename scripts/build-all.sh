#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

while IFS= read -r -d '' manifest; do
  dir="$(dirname "$manifest")"
  echo "==> Go build: $dir"
  (cd "$dir" && go build ./...)
done < <(find . -type d \( -name .git -o -name node_modules -o -name .venv \) -prune -o -name go.mod -type f -print0)

while IFS= read -r -d '' manifest; do
  echo "==> Rust build: $manifest"
  cargo build --manifest-path "$manifest" --all-targets
done < <(find . -type d \( -name .git -o -name node_modules -o -name target \) -prune -o -name Cargo.toml -type f -print0)

if [[ -f P2P-AI-Distributed/CPP/Makefile ]]; then
  echo "==> C++ build"
  make -C P2P-AI-Distributed/CPP all
fi

for project in P2P-AI-Nodes/Python; do  # the Python gateway was removed (ADR-031)
  if [[ -d "$project" ]]; then
    echo "==> Python syntax check: $project"
    python3 -m compileall -q "$project"
  fi
done

web="P2P-AI-Web/TypeScript"
if [[ -f "$web/package.json" ]]; then
  if [[ ! -d "$web/node_modules" ]]; then (cd "$web" && npm install --no-package-lock); fi
  (cd "$web" && npm run build)
fi
echo "Builds completed for each implemented source manifest."
