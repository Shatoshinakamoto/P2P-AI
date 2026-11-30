#!/usr/bin/env bash
# P1 cloud test bundle: every suite touched by the ADR-037 phase P1 change.
set -euo pipefail
cd "$1"
echo "== python: volunteer options, reach, node entrypoint"
python3 -I scripts/test_volunteer_options.py
python3 -I scripts/test_volunteer_reach.py
python3 -I scripts/test_volunteer_roles.py
python3 -I scripts/test_node_entrypoint.py
echo "== go node"
(cd P2P-AI-Nodes/Go && go vet ./... && go test ./... -count=1)
echo "== go gateway"
(cd P2P-AI-Gateways/Go && go vet ./... && go test ./... -count=1)
echo "== desktop core"
(cd P2P-AI-Desktop/core && cargo fmt --check && cargo test)
echo "== desktop app"
(cd P2P-AI-Desktop/app && npm run check && npm test)
echo "== setup bundle"
python3 -I scripts/setup_bundle.py check
echo "ALL DONE"
