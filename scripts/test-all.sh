#!/usr/bin/env bash
# Runs the real test command of every maintained component (Linux/macOS).
# Usage: scripts/test-all.sh [--e2e]
# SECURITY: strict mode; no listeners opened unless --e2e (needs e2e-matrix.ps1 / PowerShell).
# The legacy p2p-ai-model-network gateway (never compiled) was removed on 2026-11-08; P2P-AI-Gateways/Go replaces it.
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

step() { echo "==> $1"; }

step "Gateway Go";     (cd P2P-AI-Gateways/Go && go vet ./... && go test ./...)
step "Gateway Rust";   (cd P2P-AI-Gateways/Rust && cargo test)
step "Gateway Python"; (cd P2P-AI-Gateways/Python && python3 -m pytest -q)
step "Gateway TS";     (cd P2P-AI-Gateways/TypeScript && npm ci && npm test)
# Same requests against all four gateways on loopback with a mock node (docs/commands/gateway-conformance.md).
step "Gateway conformance"; python3 -m unittest P2P-AI-Gateways/conformance/test_run.py && python3 P2P-AI-Gateways/conformance/run.py
step "NodeBridge";     (cd P2P-AI-Gateways/NodeBridge && python3 -m pytest -q)
# Deterministic node tests: no host GPU probing; mocked nvidia-smi/rocm-smi/WMI output is tested.
export P2P_NODE_GPU_PROBE=0
step "Node Go";        (cd P2P-AI-Nodes/Go && go test ./...)
# Go client library and the p2pai CLI (docs/features/client-sdk-go.md); fake gateways on loopback only.
step "Clients Go";     (cd P2P-AI-Clients/Go && go vet ./... && go test ./...)
step "Clients TS";     (cd P2P-AI-Clients/TypeScript && npm ci && npm test)
step "Clients Python"; (cd P2P-AI-Clients/Python && python3 -m unittest discover -s tests)
step "Node Rust";      (cd P2P-AI-Nodes/Rust && cargo test)
step "Node Python";    (cd P2P-AI-Nodes/Python && python3 -m pytest -q)
step "Node TS";        (cd P2P-AI-Nodes/TypeScript && npm ci && npm test)
step "Node C++";       (cd P2P-AI-Nodes/CPP && cmake -S . -B build -G Ninja && cmake --build build && ctest --test-dir build --output-on-failure)
step "Runtime C++";    (cd P2P-AI-Distributed/CPP && cmake -S . -B build-ci -G Ninja && cmake --build build-ci && ctest --test-dir build-ci --output-on-failure)
step "Web";            (cd P2P-AI-Web/TypeScript && npm ci && npm run typecheck && npm run lint && npm test && npm run build)

if [[ "${1:-}" == "--e2e" ]]; then
  step "E2E matrix"
  pwsh -NoProfile -File scripts/e2e-matrix.ps1
  step "E2E tiers + web live"
  pwsh -NoProfile -File scripts/e2e-tiers.ps1 -Gateways python,go -Web
fi
echo "All component tests passed."
