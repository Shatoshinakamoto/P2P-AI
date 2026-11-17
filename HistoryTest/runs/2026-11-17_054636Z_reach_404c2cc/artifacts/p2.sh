#!/bin/bash
set -uo pipefail
cd P2P-AI-Nodes/Go
export GOTOOLCHAIN=go1.27.4
echo "== go vet"; go vet ./internal/reach/ ./cmd/p2preach/ ./cmd/p2pegress/ || exit 1
echo "== go test -race (reach, p2preach, p2pegress, egress)"; go test -count=1 -race -v ./internal/reach/ ./cmd/p2preach/ ./cmd/p2pegress/ ./internal/egress/ 2>&1 | grep -E "^(=== RUN|--- (PASS|FAIL|SKIP)|ok|FAIL|PASS)" ; rc=${PIPESTATUS[0]}
echo "== go test (whole module)"; go test -count=1 ./... 2>&1 | grep -v "no test files"; rc2=${PIPESTATUS[0]}
echo "== govulncheck"; "$(go env GOPATH)/bin/govulncheck" ./...; rc3=$?
cd ../..
echo "== python unit tests"; rc4=0; for f in scripts/test_volunteer_reach.py scripts/test_remote_gateway_e2e.py; do python3 -I "$f" 2>&1 | tail -3; [ "${PIPESTATUS[0]}" = 0 ] || rc4=1; done
echo "rc race=$rc module=$rc2 vuln=$rc3 py=$rc4"
exit $(( rc || rc2 || rc3 || rc4 ))
