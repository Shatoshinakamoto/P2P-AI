#!/usr/bin/env bash
# Runs the real test command of every maintained component (Linux/macOS).
# Usage: scripts/test-all.sh [--e2e|--e2e-all]
# --e2e runs the Go gateway against all node languages; --e2e-all runs all 4 gateways x 5 nodes.
# SECURITY: strict mode; live tests bind only to 127.0.0.1 and use per-run ephemeral identities.
# The legacy p2p-ai-model-network/gateway is excluded (does not compile; superseded by P2P-AI-Gateways/Go).
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"
if [[ -x "$root/.venv/bin/python" ]]; then export PATH="$root/.venv/bin:$PATH"; fi

step() { echo "==> $1"; }

step "Gateway Go";     (cd P2P-AI-Gateways/Go && go vet ./... && go test ./...)
step "Gateway Rust";   (cd P2P-AI-Gateways/Rust && cargo test)
step "Gateway Python"; (cd P2P-AI-Gateways/Python && python3 -m pytest -q)
step "Gateway TS";     (cd P2P-AI-Gateways/TypeScript && npm ci && npm test)
step "NodeBridge";     (cd P2P-AI-Gateways/NodeBridge && python3 -m pytest -q)
# Deterministic node tests: no host GPU probing; mocked nvidia-smi/rocm-smi/WMI output is tested.
export P2P_NODE_GPU_PROBE=0
step "Node Go";        (cd P2P-AI-Nodes/Go && go test ./...)
step "Node Rust";      (cd P2P-AI-Nodes/Rust && cargo test)
step "Node Python";    (cd P2P-AI-Nodes/Python && python3 -m pytest -q)
step "Node TS";        (cd P2P-AI-Nodes/TypeScript && npm ci && npm test)
step "Node C++";       (cd P2P-AI-Nodes/CPP && cmake -S . -B build -G Ninja && cmake --build build && ctest --test-dir build --output-on-failure)
step "Runtime C++";    (cd distributed-ai-model-network && cmake -S . -B build-ci -G Ninja && cmake --build build-ci && ctest --test-dir build-ci --output-on-failure)
step "Web";            (cd p2p-ai-model-network/web && npm ci && npm run typecheck && npm run lint && npm test && npm run build)
step "Worker Go";      (cd p2p-ai-model-network/worker && go vet ./... && go test ./...)

case "${1:-}" in
  --e2e)
    step "Live Ollama E2E: Go gateway x all node languages"
    python3 scripts/e2e-matrix.py --gateways go --nodes all
    ;;
  --e2e-all)
    step "Live Ollama E2E: all gateway languages x all node languages"
    python3 scripts/e2e-matrix.py --gateways all --nodes all
    ;;
esac
echo "All component tests passed."
