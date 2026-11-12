#!/usr/bin/env bash
# run_suites.sh -- the test suites touched by the attached-node answer check (TEST HARNESS ONLY).
# Usage (repo root): bash run_suites.sh PYTHON GOVULNCHECK
#   PYTHON       a Python with the node's requirements.txt and pytest 8.4.2 installed
#   GOVULNCHECK  the govulncheck binary
# Go 1.27.4 (GOTOOLCHAIN); vet for Linux and Windows; gateway tests with the race detector.
set -euo pipefail
py="$1" vuln="$2" root="$(pwd)"
export GOTOOLCHAIN=go1.27.4
step() { echo; echo "== $*"; }
step "gateway: vet (linux, windows), tests with -race, govulncheck"
cd "$root/P2P-AI-Gateways/Go"
go vet ./... && GOOS=windows go vet ./...
go test ./... -race -count=1
"$vuln" ./...
step "Go node: vet (linux, windows), tests, govulncheck"
cd "$root/P2P-AI-Nodes/Go"
go vet ./... && GOOS=windows go vet ./...
go test ./... -count=1
"$vuln" ./...
step "Python node: pytest"
cd "$root/P2P-AI-Nodes/Python"
P2P_NODE_GPU_PROBE=0 "$py" -m pytest -q -p no:cacheprovider tests
step "TypeScript node: npm test (after npm ci)"
cd "$root/P2P-AI-Nodes/TypeScript"
npm test 2>&1 | grep -E '^# (tests|pass|fail|skipped|todo)|^not ok' || true
npm test >/dev/null 2>&1
echo; echo "RESULT: pass"
