#!/bin/bash
# Sequential recorded runs (each manifest links to the one before): wait for the dev-all build, then build the
# three dev-core images and run the two real-stack e2e scripts on the built images.
set -uo pipefail
cd /home/user/P2P-AI
while pgrep -f "build.sh dev-all-debian12" >/dev/null; do sleep 15; done
BY="Finish housekeeping and leftover work"
for os in debian12 ubi9 ubuntu2604; do
  python3 scripts/history_test.py run --area sandbox-images --kind build --machine cloud --title "Cloud build of sandbox dev-core-$os" --by "$BY"     --what "dev-core-$os runner image, needed by the test_matrix real-stack check"     --how "scratch Dockerfile copy with the cloud proxy CA as a BuildKit secret, bases from mirror.gcr.io / registry.access.redhat.com by the same digest (projects/input)"     --input /tmp/claude-0/-home-user/bec07e67-916e-588f-adf9-bba22786e1c5/scratchpad/imgbuild --timeout 3600 -- bash /tmp/claude-0/-home-user/bec07e67-916e-588f-adf9-bba22786e1c5/scratchpad/imgbuild/build.sh dev-core-$os p2p-ai/sandbox:dev-core-$os
done
docker tag p2p-ai/sandbox-desktop-commander-debian12:dev p2p-ai/sandbox:desktop-commander-debian12
python3 scripts/history_test.py run --area desktop-commander --kind e2e --machine cloud --title "Desktop Commander real stack on the Linux-built image" --by "$BY"   --what "scripts/desktop_commander_stack_e2e.py on the first real build of sandbox desktop-commander-debian12" --how "default options" --timeout 1800   -- python3 scripts/desktop_commander_stack_e2e.py
python3 scripts/history_test.py run --area test-matrix --kind e2e --machine cloud --title "test_matrix real stack on the three dev-core images" --by "$BY"   --what "scripts/test_matrix_stack_e2e.py on real dev-core-debian12, -ubi9 and -ubuntu2604 images (first run on real images)" --how "default images, --fail-on ubuntu" --timeout 1800   -- python3 scripts/test_matrix_stack_e2e.py
echo QUEUE-DONE
