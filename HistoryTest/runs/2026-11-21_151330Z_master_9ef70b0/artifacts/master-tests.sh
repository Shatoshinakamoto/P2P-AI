#!/usr/bin/env bash
# ADR-032 phase 2 quick checks (master switch): runs the fast suites again in one recorded run.
set -euo pipefail
repo="$1"
cd "$repo"
echo "== options check"; python3 scripts/volunteer_options.py check
echo "== test_volunteer_options"; python3 -I scripts/test_volunteer_options.py
echo "== test_volunteer_reach"; python3 -I scripts/test_volunteer_reach.py
echo "== test_node_entrypoint"; python3 -I scripts/test_node_entrypoint.py
echo "== gateway master + schema tests"; (cd P2P-AI-Gateways/Go && go test -count=1 -v -run 'Master|TestConfigSchemaMatchesConfig' ./internal/gateway/ 2>&1 | grep -E '^(=== RUN|--- |ok|FAIL|PASS)')
echo "== Go node master tests"; (cd P2P-AI-Nodes/Go && go test -count=1 -v -run 'Master|ServeMaster' ./internal/node/ 2>&1 | grep -E '^(--- |ok|FAIL|PASS)')
echo "== desktop core"; (cd P2P-AI-Desktop/core && cargo test 2>&1 | grep -E '^test result|FAILED|panicked')
echo "== desktop app unit"; (cd P2P-AI-Desktop/app && npm test 2>&1 | grep -E '^# (tests|pass|fail)')
echo "all quick checks passed"
