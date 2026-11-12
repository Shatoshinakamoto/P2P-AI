#!/usr/bin/env bash
# docs_checks.sh -- docs checks for the Windows node and its socket bridge (part 3a): the generated bundle is up to
# date, the API docs list every route, and every relative link and anchor in the pages this change touched resolves.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
cd /home/user/P2P-AI
python3 -I scripts/build_docs_bundle.py --check
python3 -I scripts/check_api_docs.py | tail -1
python3 -I "$here/links.py" . docs/features/egress-proxy.md docs/commands/p2pegress.md \
  docs/configuration/volunteer-compose.md docs/features/volunteer-windows-vm.md docs/files/windows-vm-oem.md \
  docs/README.md docs/CHANGELOG.md docs/SECURITY-LOG.md
echo "docs checks: done"
