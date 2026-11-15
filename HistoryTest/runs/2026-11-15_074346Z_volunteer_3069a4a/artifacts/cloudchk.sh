#!/bin/bash
set -u
cd /home/user/P2P-AI
rc=0
bash -n deploy/volunteer/setup.sh || rc=1
python3 -I scripts/test_volunteer_roles.py 2>&1 | tail -3 || rc=1
python3 -I scripts/test_volunteer_ollama_pick.py 2>&1 | tail -3 || rc=1
python3 -I scripts/test_volunteer_options.py 2>&1 | tail -3 || rc=1
python3 -I scripts/volunteer_options.py check || rc=1
python3 -I scripts/volunteer_options.py render --check || rc=1
python3 -I scripts/test_shell_regex_bounds.py 2>&1 | tail -2 || rc=1
exit $rc
