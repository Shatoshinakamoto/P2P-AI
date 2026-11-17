#!/usr/bin/env bash
# Runs the script tests touched by ADR-030 on this checkout and, for comparison, on origin/main (worktree path $1).
set -uo pipefail
main_wt="$1"; rc=0
for t in test_release test_check_api_docs test_build_docs_bundle test_check_dockerfile_pins test_sast_gate test_p2p_runner test_compose_hardening_check test_mock_ollama; do
  out=$(python3 -I "scripts/$t.py" 2>&1); code=$?
  echo "== branch $t: exit $code"; echo "$out" | grep -E "^(Ran|OK|FAILED|FAIL:)"
  if [ $code -ne 0 ]; then
    mout=$(cd "$main_wt" && python3 -I "scripts/$t.py" 2>&1); mcode=$?
    echo "   main $t: exit $mcode"; echo "$mout" | grep -E "^(Ran|OK|FAILED|FAIL:)" | sed 's/^/   /'
    rc=1
  fi
done
echo "== check_api_docs (branch)"; python3 -I scripts/check_api_docs.py | grep -E "missing|total"
echo "== check_api_docs (main)"; (cd "$main_wt" && python3 -I scripts/check_api_docs.py | grep -E "total")
echo "== docs bundle"; python3 -I scripts/build_docs_bundle.py >/dev/null; python3 -I scripts/build_docs_bundle.py --check
exit $rc
