# This run is marked INVALID: 2026-11-14_184958Z_load_20c981a-2

## 2026-11-14 18:50 UTC

Reason: Harness fault: the recorder started 'bash' through Windows' search order, which found the WSL bash in System32 (no distribution installed), so load-soak.sh never ran ('execvpe(/bin/bash) failed'). Nothing was tested. Rerun with Git Bash's full path.

The files of the run are kept as they were recorded.
