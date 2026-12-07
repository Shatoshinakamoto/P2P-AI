#!/usr/bin/env bash
# LAN discovery (ADR-026 option B): lanfind package, the whole Go node package (discovery_lan + regressions) and the
# whole Go gateway package (discovery_lan + regressions). Run from the repository root.
set -euo pipefail
echo "== go: lanfind"
(cd P2P-AI-Nodes/Go && go vet ./lanfind/ ./internal/node/ && go test -count=1 -v ./lanfind/ 2>&1 | grep -E '^(--- |ok|FAIL)')
echo "== go: node package"
(cd P2P-AI-Nodes/Go && go test -count=1 ./internal/node/ && go test -count=1 -v -run 'LAN' ./internal/node/ 2>&1 | grep -E '^(--- |ok|FAIL)|^    --- ')
echo "== go: gateway package"
(cd P2P-AI-Gateways/Go && go vet ./internal/gateway/ && go test -count=1 ./internal/gateway/ && go test -count=1 -v -run 'LANDiscovery' ./internal/gateway/ 2>&1 | grep -E '^(--- |ok|FAIL)')
