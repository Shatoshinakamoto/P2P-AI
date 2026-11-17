# This run is marked INVALID: 2026-11-17_085039Z_scripts_8120fba

## 2026-11-17 08:51 UTC

Reason: The wrapper loop piped each test through tail, so a failing test did not change the exit code and the run was recorded as pass although test_release, test_check_api_docs and test_check_dockerfile_pins reported a failure. Also, check_api_docs showed one route (/n/{}/api/chat) that this branch had left undocumented. Re-run with a correct wrapper and the doc fix: the next scripts run.

The files of the run are kept as they were recorded.
