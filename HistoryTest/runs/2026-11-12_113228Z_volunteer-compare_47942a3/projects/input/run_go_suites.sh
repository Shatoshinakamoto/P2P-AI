#!/usr/bin/env bash
# run_go_suites.sh -- the Go suites touched by instant pickup (TEST HARNESS ONLY).
# Usage (repo root): bash run_go_suites.sh GOVULNCHECK
set -euo pipefail
vuln="$1" root="$(pwd)"
export GOTOOLCHAIN=go1.27.4
echo "== gateway: vet (linux, windows), tests with -race, govulncheck"
cd "$root/P2P-AI-Gateways/Go"
go vet ./... && GOOS=windows go vet ./...
go test ./... -race -count=1
"$vuln" ./...
echo "== Go node: vet (linux, windows), tests with -race, govulncheck"
cd "$root/P2P-AI-Nodes/Go"
go vet ./... && GOOS=windows go vet ./...
go test ./... -race -count=1
"$vuln" ./...
echo "RESULT: pass"
