#!/usr/bin/env bash
# Copy the TandemForge Python package and the test venv to /tmp/tfn and run the given pytest
# arguments as the unprivileged "nobody" user (the host runner refuses root).
set -euo pipefail
S=/tmp/claude-0/-home-user/7297304c-2bc3-5632-87fd-05ab92061700/scratchpad
rm -rf /tmp/tfn && mkdir -p /tmp/tfn/home
cp -a "$S/tfvenv" /tmp/tfn/venv
cp -a /home/user/tandemforge/packages/python /tmp/tfn/py
find /tmp/tfn/py -name __pycache__ -prune -exec rm -rf {} +
printf '/tmp/tfn/py/src' > /tmp/tfn/venv/lib/python3.13/site-packages/_editable_impl_tandemforge_orchestrator.pth
chmod -R a+rX /tmp/tfn && chown -R 65534:65534 /tmp/tfn/home /tmp/tfn/py
cd /tmp/tfn/py
exec setpriv --reuid=65534 --regid=65534 --clear-groups env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=/tmp/tfn/home LANG=C.UTF-8 \
  /tmp/tfn/venv/bin/python -m pytest -p no:cacheprovider "$@"
