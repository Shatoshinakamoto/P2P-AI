#!/usr/bin/env bash
# Run the phase 5a session end-to-end check as "nobody" with world-readable copies of the venv, TandemForge and the
# P2P-AI Python node test helpers.
set -euo pipefail
S=/tmp/claude-0/-home-user/7297304c-2bc3-5632-87fd-05ab92061700/scratchpad
rm -rf /tmp/tfn && mkdir -p /tmp/tfn/home /tmp/tfn/tmp /tmp/tfn/p2pai/P2P-AI-Nodes
cp -a "$S/tfvenv" /tmp/tfn/venv
cp -a /home/user/tandemforge/packages/python /tmp/tfn/py
cp -a /home/user/P2P-AI/P2P-AI-Nodes/Python /tmp/tfn/p2pai/P2P-AI-Nodes/Python
find /tmp/tfn -name __pycache__ -prune -exec rm -rf {} +
printf '/tmp/tfn/py/src' > /tmp/tfn/venv/lib/python3.13/site-packages/_editable_impl_tandemforge_orchestrator.pth
cp "$S/e2e/tf_session_e2e.py" /tmp/tfn/
chmod -R a+rX /tmp/tfn && chown -R 65534:65534 /tmp/tfn/home /tmp/tfn/tmp
cd /tmp/tfn
exec setpriv --reuid=65534 --regid=65534 --clear-groups env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=/tmp/tfn/home \
  TMPDIR=/tmp/tfn/tmp LANG=C.UTF-8 /tmp/tfn/venv/bin/python -I /tmp/tfn/tf_session_e2e.py /tmp/tfn/p2pai
