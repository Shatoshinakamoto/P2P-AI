#!/usr/bin/env bash
# Re-runs PR 672's Go tests after merging main (PR 671): node package, reachagent, gateway reach/schema/discovery.
set -euo pipefail
cd P2P-AI-Nodes/Go && go test -count=1 ./internal/node/ ./internal/reach/ ./reachagent/
cd ../../P2P-AI-Gateways/Go && go test -count=1 ./internal/gateway/ -run 'ReachServe|ConfigSchema|Discovery' -v 2>&1 | grep -E '^(=== RUN|--- |ok|FAIL|PASS)' | grep -v '=== RUN'
