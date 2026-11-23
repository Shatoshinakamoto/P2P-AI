# PC round 5 — TandemForge rerun at 3810b76

Short rerun after round 4's 2 failures in `tests/test_mission_scope.py`.
Details and the results table are in `tf/steps.md`.
`run-log.ps1` is the logging wrapper (copied from round 4): it writes each command's full output,
the UTC start and end times and the exit code to a `.log` file (LF, UTF-8 without BOM, account name redacted).
