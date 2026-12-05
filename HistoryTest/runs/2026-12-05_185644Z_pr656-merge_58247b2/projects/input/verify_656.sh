#!/usr/bin/env bash
# Verify PR 656 (volunteer node join files, ADR-039 M1c) after merging current main into it.
set -euo pipefail
echo "== go vet + test (P2P-AI-Nodes/Go)"; (cd P2P-AI-Nodes/Go && go vet ./... && go test -count=1 ./... 2>&1 | tail -20)
echo "== python script tests"; for t in scripts/test_local_ci.py scripts/test_node_entrypoint.py; do echo "-- $t"; python3 -I -m pytest -q "$t" 2>&1 | tail -3; done; echo "-- scripts/test_volunteer_upstreams.py (unittest runner; its mixin classes are not pytest-collectable)"; python3 -I scripts/test_volunteer_upstreams.py 2>&1 | tail -3
echo "== bash syntax"; bash -n deploy/node-native-entrypoint.sh && bash -n deploy/volunteer/setup.sh && echo ok
echo "== json/yaml parse"; python3 -c "import json,yaml;json.load(open('deploy/volunteer/options.json'));yaml.safe_load(open('deploy/volunteer/compose.upstreams.yml'));print('ok')"
