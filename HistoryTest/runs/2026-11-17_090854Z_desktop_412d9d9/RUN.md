# 2026-11-17_090854Z_desktop_412d9d9 — Security page: core security.rs, two Tauri commands, page and UI smoke

- **Date (UTC) / duration:** 2026-11-17T09:08:54Z / 18.8 s
- **Requested by / task or thread:** desktop admin port thread: Security tab
- **Commit / branch / PR:** 412d9d9e9111507db502798dd4bfe4cad5ee73de / claude/project-thread-1y6zcp
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

The new Security page (redesign R3, V10 isolation check and V7 outgoing requests): core security.rs (probe choice from .env, fail-closed probe parsing, egress log parsing), the isolation_check and egress_log commands, Security.tsx and its smoke checks, plus every other desktop check so nothing regressed.

## How it was run

bash sec-tests.sh: core and shell fmt, clippy -D warnings and tests; tsc; node unit tests; vite build; Playwright UI smoke with mocked IPC (light and dark).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped 0 (packages); exit code 0; duration 18.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

From the repository root: bash projects/input/sec-tests.sh (cargo, Node 22 and the pre-installed Chromium).

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/security-light.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/sec-tests.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_090854Z_desktop_412d9d9`
