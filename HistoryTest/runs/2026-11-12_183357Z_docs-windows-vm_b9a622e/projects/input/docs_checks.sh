#!/usr/bin/env bash
# docs_checks.sh -- docs checks for the Windows runner in the VM (part 2b): the generated bundle is up to date, the API
# docs list every route, and every relative link and anchor in the pages this change touched resolves.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
cd /home/user/P2P-AI
python3 -I scripts/build_docs_bundle.py --check
python3 -I scripts/check_api_docs.py | tail -1
python3 -I "$here/links.py" . docs/files/windows-vm-oem.md docs/features/volunteer-windows-vm.md \
  docs/configuration/volunteer-compose.md docs/CHANGELOG.md docs/SECURITY-LOG.md
echo "docs checks: done"
