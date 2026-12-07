#!/bin/bash
# NB7 unit and component checks (Go node + gateway, desktop core + shell, frontend, scripts).
set -euo pipefail
R=$(pwd)
echo "== go node"; (cd "$R/P2P-AI-Nodes/Go" && go vet ./internal/webbroker ./internal/webrunner ./cmd/p2pweb ./internal/node && go test -race -count=1 ./internal/webbroker ./internal/webrunner ./cmd/p2pweb ./internal/node ./internal/egress)
echo "== go gateway"; (cd "$R/P2P-AI-Gateways/Go" && go vet ./internal/gateway && go test -count=1 ./internal/gateway)
echo "== desktop core"; (cd "$R/P2P-AI-Desktop/core" && cargo fmt --check && cargo clippy --quiet --all-targets -- -D warnings && cargo test --quiet)
echo "== desktop shell"; (cd "$R/P2P-AI-Desktop/app/src-tauri" && cargo fmt --check && cargo clippy --quiet -- -D warnings)
echo "== frontend"; (cd "$R/P2P-AI-Desktop/app" && npm run -s check && npm test --silent)
echo "== scripts"; python3 -m pytest -q scripts/test_native_bin.py scripts/test_release_app.py
python3 -I scripts/setup_bundle.py check
echo "ALL OK"
