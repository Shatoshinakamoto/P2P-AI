#!/usr/bin/env bash
# Cloud test run for native reach (ADR-026 phase 6): Go node + gateway suites, desktop core builtin tests.
set -euo pipefail
cd "$1"
echo "== go node: vet + test ./..."
(cd P2P-AI-Nodes/Go && go vet ./... && go test ./... -count=1 2>&1 | grep -E '^(ok|FAIL|---)|--- FAIL' )
echo "== go node: new reach tests, verbose"
(cd P2P-AI-Nodes/Go && go test ./internal/node -run 'TestGatewayClientThroughOwnRelayDialer|TestDiscoverProbesAndJoinsRelayedGateway|TestReachConfigValidation' -count=1 -v 2>&1 | grep -E '^(=== RUN|--- |ok|FAIL|PASS)')
echo "== go gateway: vet + test ./..."
(cd P2P-AI-Gateways/Go && go vet ./... && go test ./... -count=1 2>&1 | grep -E '^(ok|FAIL|---)|--- FAIL')
echo "== go gateway: new reach-serve tests, verbose"
(cd P2P-AI-Gateways/Go && go test ./internal/gateway -run 'TestReachServe|TestConfigSchemaMatchesConfig' -count=1 -v 2>&1 | grep -E '^(=== RUN|--- |ok|FAIL|PASS)')
echo "== desktop core: builtin tests + fmt"
(cd P2P-AI-Desktop/core && cargo fmt --check && cargo test --lib builtin 2>&1 | grep -E '^test |test result')
echo "== gofmt on changed Go files"
test -z "$(gofmt -l P2P-AI-Nodes/Go/internal/node/reach_client.go P2P-AI-Nodes/Go/internal/node/reach_client_test.go P2P-AI-Nodes/Go/reachagent P2P-AI-Gateways/Go/internal/gateway/reach_serve.go P2P-AI-Gateways/Go/internal/gateway/reach_serve_test.go P2P-AI-Nodes/Go/internal/node/config.go P2P-AI-Nodes/Go/internal/node/discovery.go P2P-AI-Gateways/Go/internal/gateway/config.go P2P-AI-Gateways/Go/internal/gateway/admin_ui.go)"
echo ALL-PASS
