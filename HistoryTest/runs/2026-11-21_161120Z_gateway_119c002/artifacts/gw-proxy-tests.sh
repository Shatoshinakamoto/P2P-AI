#!/usr/bin/env bash
# Go gateway: client address behind trusted proxies (client_ip.go) and the full gateway suite.
set -euo pipefail
cd "$1/P2P-AI-Gateways/Go"
echo "== client_ip tests"; go test -count=1 -v -run 'ClientIP|TrustedProxies|TestConfigSchemaMatchesConfig' ./internal/gateway/ 2>&1 | grep -E '^(--- |ok|FAIL)'
echo "== go vet + full suite"; go vet ./... && go test -count=1 ./... 2>&1 | grep -E '^(ok|FAIL|---)'
