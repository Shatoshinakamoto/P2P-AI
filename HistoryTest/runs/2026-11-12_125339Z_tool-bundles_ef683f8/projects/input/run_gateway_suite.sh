#!/usr/bin/env bash
# run_gateway_suite.sh -- vet and test the Go gateway module for the desktop-commander bundle.
# SECURITY: runs only local Go tooling on the checked-out tree; no network beyond the module cache.
set -euo pipefail
cd P2P-AI-Gateways/Go
export GOTOOLCHAIN=go1.27.4
go version
echo "== go vet ./..."
go vet ./...
echo "== GOOS=windows go vet ./..."
GOOS=windows go vet ./...
echo "== go test ./internal/gateway/ -run TestToolBundle -v"
go test ./internal/gateway/ -run 'TestToolBundle' -count=1 -v 2>&1 | grep -E '^(=== RUN|--- |ok|FAIL|PASS)'
echo "== go test ./... -count=1"
go test ./... -count=1
