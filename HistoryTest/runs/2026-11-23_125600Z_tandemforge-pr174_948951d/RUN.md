# 2026-11-23_125600Z_tandemforge-pr174_948951d — TandemForge PR #174 on the PC: desktop tsc, check tests, Find checks recheck

- **Date (UTC) / duration:** 2026-11-23T12:56:00Z / 1200.0 s
- **Requested by / task or thread:** ide-tf-finish-thread
- **Commit / branch / PR:** 948951d / TandemForge #174
- **Area / components under test:** tandemforge-pr174 (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Verify that #174 restores the desktop build and that the check detection and sandbox tests pass on Windows.

## How it was run

tf-ws detached at 948951d (no local fixes), npm ci + npx tsc --noEmit in apps/desktop, pytest on test_check_detect, test_check_sandbox and test_hostrun_windows (Python 3.14.10 venv), release exe and 'Find checks in the project' on a plain pytest folder.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

npm ci 0 vulnerabilities; tsc 0 errors; pytest 75 passed, 6 skipped (5 Linux/macOS only, 1 needs an admin icacls), 151.6 s; Find checks adds python-tests (pytest).

passed 75, failed not counted, skipped 6; duration 1200.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `948951d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/round3-binaries.txt`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/tf/01-checkout.log`: log of the run
- `logs/tf/02-npm-ci.log`: log of the run
- `logs/tf/03-tsc-noemit.log`: log of the run
- `logs/tf/04-pytest.log`: log of the run
- `logs/tf/04b-pytest-rs.log`: log of the run
- `logs/tf/05-build-release.log`: log of the run
- `logs/tf/app-stderr.log`: log of the run
- `logs/tf/backend.log`: log of the run
- `logs/tf/console.log`: log of the run
- `logs/tf/steps.md`: log of the run
- `logs/tf/times.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_125600Z_tandemforge-pr174_948951d`
