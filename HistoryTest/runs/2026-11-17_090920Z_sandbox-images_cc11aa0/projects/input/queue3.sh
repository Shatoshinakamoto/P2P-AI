#!/bin/bash
set -uo pipefail
cd /home/user/P2P-AI
while pgrep -f "build.sh dev-core-ubuntu2604" >/dev/null; do sleep 10; done
BY="Finish housekeeping and leftover work"
python3 scripts/history_test.py note 2026-11-17_084940Z_sandbox-images_cc11aa0 --text "microdnf has no sslcacert --setopt; the next run writes sslcacert into ubi.repo for that RUN and removes it again."
python3 scripts/history_test.py run --area sandbox-images --kind build --machine cloud --title "Cloud build of sandbox dev-core-ubi9 (re-run 2)" --by "$BY"   --what "dev-core-ubi9 runner image" --how "scratch Dockerfile copy: proxy CA as a BuildKit secret, written into ubi.repo as sslcacert for the install RUN only and removed after; base from registry.access.redhat.com by the same digest (projects/input)"   --input /tmp/claude-0/-home-user/bec07e67-916e-588f-adf9-bba22786e1c5/scratchpad/imgbuild --timeout 3600 -- bash /tmp/claude-0/-home-user/bec07e67-916e-588f-adf9-bba22786e1c5/scratchpad/imgbuild/build.sh dev-core-ubi9 p2p-ai/sandbox:dev-core-ubi9
python3 scripts/history_test.py run --area test-matrix --kind e2e --machine cloud --title "test_matrix real stack on the three dev-core images" --by "$BY"   --what "scripts/test_matrix_stack_e2e.py on real dev-core-debian12, -ubi9 and -ubuntu2604 images (first run on real images)" --how "default images, --fail-on ubuntu" --timeout 1800   -- python3 scripts/test_matrix_stack_e2e.py
echo QUEUE3-DONE
