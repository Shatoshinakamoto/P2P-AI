#!/usr/bin/env bash
# Verify dependabot PRs #650/#651/#652 merged together onto P2P-AI main (merge-ready thread).
set -euo pipefail
V="$1"   # path to a venv with pytest + pip-audit
echo "== dockerfile pins"; python3 -I scripts/check-dockerfile-pins.py | tail -1
echo "== workflow yaml"; python3 -c "import yaml;yaml.safe_load(open('.github/workflows/ci-cd.yml'));print('ci-cd.yml parses')"
echo "== hash-locked install node-punch.txt"; "$V/bin/pip" install -q --require-hashes -r deploy/requirements/node-punch.txt 2>&1 | grep -v notice || true
"$V/bin/python" -c "import aioquic;print('aioquic',aioquic.__version__)"
echo "== numpy 2.5.5 hash-locked download"; D="$(mktemp -d)"; sed -n '/^numpy==/,/# via/p' deploy/requirements/sandbox-dev-data.txt | grep -v '# via' > "$D/req.txt"
"$V/bin/pip" download -q --no-deps --require-hashes -d "$D/dl" -r "$D/req.txt" 2>&1 | grep -v notice || true; ls "$D/dl"
echo "== QUIC tests"; (cd P2P-AI-Nodes/Python && "$V/bin/python" -m pytest -q tests/test_reach_quic.py)
echo "== pip-audit"; for f in deploy/requirements/node-punch.txt deploy/requirements/sandbox-dev-data.txt; do echo "$f"; "$V/bin/pip-audit" --require-hashes --disable-pip -r "$f"; done
