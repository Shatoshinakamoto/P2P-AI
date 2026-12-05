#!/usr/bin/env bash
# Verify the squash of PR 658 (without the P2P-AI-Private mirror, ids renumbered) on top of P2P-AI main.
set -euo pipefail
echo "== no private mirror"; test ! -e P2P-AI-Private && echo "P2P-AI-Private/ absent"
echo "== go vet + test: node"; (cd P2P-AI-Nodes/Go && go vet ./... && go test -count=1 ./... 2>&1 | grep -v "no test files")
echo "== go vet + test: gateway"; (cd P2P-AI-Gateways/Go && go vet ./... && go test -count=1 -timeout 40m ./... 2>&1 | grep -v "no test files")
echo "== directory (TypeScript)"; (cd decentralized/directory && npm ci --no-fund --no-audit >/dev/null && npm test 2>&1 | grep -E "^# (tests|pass|fail)")
echo "== python script tests"
for t in test_capacity_model.py test_license_policy.py test_nexus_profile_contract.py test_node_entrypoint.py test_licence_mirror_sync_check.py test_build_docs_bundle.py; do
  [ -f "scripts/$t" ] || continue; echo "-- $t"; python3 -I -m pytest -q "scripts/$t" 2>&1 | tail -1; done
echo "== repo checks"
python3 -I scripts/nexus_profile_contract.py check
python3 -I scripts/licence_mirror_sync_check.py | tail -1
python3 -I scripts/setup_bundle.py check
python3 -I scripts/build_docs_bundle.py --check && echo "DOCUMENTATION.md up to date"
python3 -I scripts/check-dockerfile-pins.py | tail -1
python3 -c "import yaml;yaml.safe_load(open('.github/workflows/ci-cd.yml'));print('ci-cd.yml parses')"
bash -n deploy/node-native-entrypoint.sh && echo "entrypoint syntax ok"
