#!/usr/bin/env bash
# docs_checks.sh -- docs checks for the Windows VM frame: bundle up to date, API docs, unit tests of both checkers,
# the hardening check tests and the shell regex bounds. Scratch harness (archived in HistoryTest).
set -euo pipefail
python3 -I scripts/build_docs_bundle.py --check
python3 -I scripts/check_api_docs.py | tail -1
python3 -m unittest -q scripts/test_build_docs_bundle.py scripts/test_check_api_docs.py scripts/test_compose_hardening_check.py 2>&1 | tail -3
python3 -I scripts/test_shell_regex_bounds.py 2>&1 | tail -2
bash -n deploy/volunteer/setup.sh deploy/volunteer/windows/p2p-windows-entry.sh && echo "bash -n: ok"
echo "docs checks: done"
