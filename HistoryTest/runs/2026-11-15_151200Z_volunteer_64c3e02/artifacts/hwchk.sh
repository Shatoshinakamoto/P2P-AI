#!/bin/bash
# Hardware profile checks: setup syntax, new and existing volunteer tests, guard tests, options list,
# Compose hardening and config of the volunteer stack, shell portability, docs.
set -u
cd /home/user/P2P-AI
rc=0
t() { echo "== $*"; "$@" 2>&1 | tail -4; [ "${PIPESTATUS[0]}" = 0 ] || { echo "FAILED: $*"; rc=1; }; }
t bash -n deploy/volunteer/setup.sh
t python3 -I scripts/test_volunteer_hardware.py
t python3 -I scripts/test_volunteer_roles.py
t python3 -I scripts/test_volunteer_ollama_pick.py
t python3 -I scripts/test_volunteer_options.py
t python3 -I scripts/volunteer_options.py check
t python3 -I scripts/volunteer_options.py render --check
t python3 -I scripts/test_ollama_guard.py
t python3 -I scripts/test_volunteer_setup_ps1.py
t python3 -I scripts/test_shell_regex_bounds.py
t python3 -I scripts/compose-hardening-check.py --placeholders --allow-public-ports -f deploy/volunteer/compose.yml --profile gateway --profile ollama --profile linux --profile web --profile host-ollama
t python3 scripts/build_docs_bundle.py --check
t bash /tmp/claude-0/-home-user/2d130e76-662f-5ce5-9530-5154c7202032/scratchpad/doccheck.sh
exit $rc
