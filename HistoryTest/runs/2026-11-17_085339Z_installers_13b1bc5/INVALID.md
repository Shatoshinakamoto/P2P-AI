# This run is marked INVALID: 2026-11-17_085339Z_installers_13b1bc5

## 2026-11-17 08:54 UTC

Reason: The check script exited 2: 'dpkg-deb -c | grep -q' broke the pipe under set -o pipefail. The bundle itself built and listed LICENSE, NOTICE and THIRD-PARTY-NOTICES.txt, but the verdict pass was given before the exit code was seen. Re-run with a fixed script.

The files of the run are kept as they were recorded.
