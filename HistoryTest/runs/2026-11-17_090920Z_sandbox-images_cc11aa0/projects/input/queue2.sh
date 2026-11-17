#!/bin/bash
set -uo pipefail
cd /home/user/P2P-AI
while pgrep -f "desktop_commander_stack_e2e" >/dev/null; do sleep 10; done
BY="Finish housekeeping and leftover work"
python3 scripts/history_test.py invalidate 2026-11-17_084602Z_sandbox-images_975420c --reason "The image built (sha256:f1ec69d0..., 4.1 GB) but build.sh was edited while bash was still reading it, so the script ended with a syntax error (exit 2). Re-run as a new record."
python3 scripts/history_test.py note 2026-11-17_084328Z_sandbox-images_975420c --text "Docker Hub answered 429 Too Many Requests in the cloud; the next run takes the same digests from mirror.gcr.io."
python3 scripts/history_test.py note 2026-11-17_084839Z_sandbox-images_975420c --text "microdnf did not trust the cloud proxy CA; the next run passes --setopt=sslcacert with the BuildKit secret."
python3 scripts/history_test.py note 2026-11-17_084842Z_sandbox-images_975420c --text "apt runs as _apt and could not read the 0400 secret; the next run mounts it with mode=0444."
for img in dev-all-debian12:p2p-ai/sandbox-dev-all-debian12:dev dev-core-ubi9:p2p-ai/sandbox:dev-core-ubi9 dev-core-ubuntu2604:p2p-ai/sandbox:dev-core-ubuntu2604; do
  n=${img%%:*}; t=${img#*:}
  python3 scripts/history_test.py run --area sandbox-images --kind build --machine cloud --title "Cloud build of sandbox $n (re-run)" --by "$BY"     --what "$n runner image" --how "scratch Dockerfile copy with the cloud proxy CA as a BuildKit secret, digest-pinned bases via mirrors (projects/input)"     --input /tmp/claude-0/-home-user/bec07e67-916e-588f-adf9-bba22786e1c5/scratchpad/imgbuild --timeout 3600 -- bash /tmp/claude-0/-home-user/bec07e67-916e-588f-adf9-bba22786e1c5/scratchpad/imgbuild/build.sh $n $t
done
python3 scripts/history_test.py run --area test-matrix --kind e2e --machine cloud --title "test_matrix real stack on the three dev-core images" --by "$BY"   --what "scripts/test_matrix_stack_e2e.py on real dev-core-debian12, -ubi9 and -ubuntu2604 images (first run on real images)" --how "default images, --fail-on ubuntu" --timeout 1800   -- python3 scripts/test_matrix_stack_e2e.py
echo QUEUE2-DONE
