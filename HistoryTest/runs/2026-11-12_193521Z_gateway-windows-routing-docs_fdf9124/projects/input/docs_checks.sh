#!/usr/bin/env bash
# docs_checks.sh -- docs checks for part 3b (Windows probe and OS routing in the gateway): the generated bundle is up
# to date, the API docs list every route, and every relative link and anchor in the pages this change touched
# resolves. Scratch harness (archived in HistoryTest); reads the repository only.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
cd /home/user/P2P-AI
python3 -I scripts/build_docs_bundle.py --check
python3 -I scripts/check_api_docs.py | tail -1
python3 -I "$here/links.py" . docs/features/probe-jobs.md docs/features/sandbox-runner.md \
  docs/features/volunteer-windows-vm.md docs/api/gateway.md docs/README.md docs/CHANGELOG.md docs/SECURITY-LOG.md \
  P2P-AI-Gateways/docs/CHANGELOG.md
echo "docs checks: done"
