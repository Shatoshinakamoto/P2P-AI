# 2026-11-23_132616Z_tandemforge-pr174_e646b00 — TandemForge PR #174 at e646b00 on the PC: sandbox mkdir shim, acl probe, whole Python suite

- **Date (UTC) / duration:** 2026-11-23T13:26:16Z / 840.0 s
- **Requested by / task or thread:** ide-tf-finish-thread
- **Commit / branch / PR:** e646b00 / TandemForge #174
- **Area / components under test:** tandemforge-pr174 (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Verify the Windows check-sandbox shim for Python 3.13+ owner-only folders, and run the whole suite.

## How it was run

tf-ws detached at e646b00, venv Python 3.14.10: the 3 sandbox/detect test files with -rs; round-3 acl-probe (4 cases) through check_sandbox wrap/finish; icacls /findsid cleanup check; python -m pytest -q -p no:randomly in packages/python.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Targeted: 77 passed, 6 skipped (both new tests pass). acl-probe i-iv all exit 0, tmp_path passes with no PytestCacheWarning; no grants left. Whole suite: 957 passed, 2 failed, 91 skipped (449 s).

passed 957, failed 2, skipped 91; duration 840.0 s.

## Failures and analysis

tests/test_mission_scope.py::test_detect_checks_from_build_files and ::test_scope_route_returns_plan_checks_and_emits_progress: an extra duplicate 'tests-python-tests' check from 948951d's plain-folder detection (passes at 140f4be). Fixed in 3810b76, to be rerun. Also: test runs leave TandemForge.HostRun.* AppContainer profiles (59 now).

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `e646b00` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/README.md`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/tf/01-checkout.log`: log of the run
- `logs/tf/02-pytest-targeted.log`: log of the run
- `logs/tf/02b-pytest-new-tests-verbose.log`: log of the run
- `logs/tf/04-pytest-full.log`: log of the run
- `logs/tf/04b-pytest-mission-scope-alone.log`: log of the run
- `logs/tf/04c-pytest-mission-scope-at-140f4be.log`: log of the run
- `logs/tf/04d-pytest-mission-scope-at-948951d.log`: log of the run
- `logs/tf/sandbox/03-acl-probe.log`: log of the run
- `logs/tf/sandbox/03b-cleanup-findsid.log`: log of the run
- `logs/tf/sandbox/acl-probe.json`: log of the run
- `logs/tf/sandbox/acl-probe.py`: log of the run
- `logs/tf/steps.md`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_132616Z_tandemforge-pr174_e646b00`
