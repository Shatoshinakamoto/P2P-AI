#!/usr/bin/env bash
# Run the phase 5b project-copies end-to-end check as "nobody" with world-readable copies of the venv, TandemForge and the
# P2P-AI Python node test helpers.
set -euo pipefail
S=/tmp/claude-0/-home-user/7297304c-2bc3-5632-87fd-05ab92061700/scratchpad
rm -rf /tmp/tfc5 && mkdir -p /tmp/tfc5/home /tmp/tfc5/tmp /tmp/tfc5/p2pai/P2P-AI-Nodes
cp -a "$S/tfvenv" /tmp/tfc5/venv
cp -a /home/user/tandemforge/packages/python /tmp/tfc5/py
cp -a /home/user/P2P-AI/P2P-AI-Nodes/Python /tmp/tfc5/p2pai/P2P-AI-Nodes/Python
find /tmp/tfc5 -name __pycache__ -prune -exec rm -rf {} +
printf '/tmp/tfc5/py/src' > /tmp/tfc5/venv/lib/python3.13/site-packages/_editable_impl_tandemforge_orchestrator.pth
cp "$S/e2e/tf_copies_e2e.py" /tmp/tfc5/
chmod -R a+rX /tmp/tfc5 && chown -R 65534:65534 /tmp/tfc5/home /tmp/tfc5/tmp
cd /tmp/tfc5
exec setpriv --reuid=65534 --regid=65534 --clear-groups env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=/tmp/tfc5/home \
  TMPDIR=/tmp/tfc5/tmp LANG=C.UTF-8 /tmp/tfc5/venv/bin/python -I /tmp/tfc5/tf_copies_e2e.py /tmp/tfc5/p2pai
