#!/usr/bin/env bash
# docs_checks.sh -- docs checks for part 3d and the os-windows toolkit (Windows builds of the OS inspection tools, the runner environment fix, services_status and event_log_tail): the generated bundle is up to
# date, the API docs list every route, and every relative link and anchor in the pages this change touched resolves.
# Scratch harness (archived in HistoryTest); reads the repository only.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
cd /home/user/P2P-AI
python3 -I scripts/build_docs_bundle.py --check
python3 -I scripts/check_api_docs.py | tail -1
python3 -I "$here/links.py" . docs/features/volunteer-windows-vm.md docs/files/mcp-toolkits.md \
  docs/features/tool-bundles.md docs/features/toolkit-orchestration.md docs/features/node-net-compose-desktop-design.md \
  docs/features/tool-capability-plan.md docs/CHANGELOG.md docs/SECURITY-LOG.md P2P-AI-Gateways/docs/CHANGELOG.md \
  docs/features/sandbox-runner.md docs/features/volunteer-all-in-one.md deploy/volunteer/README.md P2P-AI-Nodes/docs/CHANGELOG.md
echo "docs checks: done"
