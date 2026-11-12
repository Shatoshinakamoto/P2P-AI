#!/usr/bin/env bash
# Gateway module tests and vet (web_browse), the helper tests of remote_gateway_e2e.py and the
# toolkit manifest check. Run from the repository root.
set -euo pipefail
export GOTOOLCHAIN=go1.27.4
echo "== gofmt"; test -z "$(cd P2P-AI-Gateways/Go && gofmt -l internal cmd)" && echo "gofmt clean"
echo "== go vet"; (cd P2P-AI-Gateways/Go && go vet ./...)
echo "== go test (gateway module)"; (cd P2P-AI-Gateways/Go && go test -count=1 ./... 2>&1 | grep -E '^(ok|FAIL|---|panic)' )
echo "== web_browse tests (verbose names)"; (cd P2P-AI-Gateways/Go && go test -count=1 -v -run 'TestParseNetCapsBrowser|TestNetBrowseSteps|TestNetBrowseInput|TestWebBrowse|TestAgentRunWebBrowseTypedText|TestToolkitRegistryMatchesTable|TestAgentToolExamples|TestWebFetch|TestAgentRunWebFetchApproval|TestAutoApproveStopsForTheWeb' ./internal/gateway 2>&1 | grep -E '^(=== RUN|--- (PASS|FAIL)|ok|FAIL)' | grep -v '=== RUN')
echo "== node module: web client and webrunner"; (cd P2P-AI-Nodes/Go && go test -count=1 ./internal/node ./internal/webrunner ./cmd/p2pweb ./cmd/p2pweb-probe 2>&1 | grep -E '^(ok|FAIL|---|panic|\?)')
echo "== python helpers"; python3 -m unittest scripts/test_remote_gateway_e2e.py 2>&1 | tail -3
echo "== toolkit manifests"; python3 -c "import json,glob; [json.load(open(p)) for p in glob.glob('deploy/toolkits/*.json')]; print('manifests parse')"
