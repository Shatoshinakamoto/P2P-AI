# 2026-11-17_130550Z_desktop_ac6eb53 — Files and history page: core file_history.rs, file_history command, page and UI smoke

- **Date (UTC) / duration:** 2026-11-17T13:05:50Z / 27.7 s
- **Requested by / task or thread:** desktop admin port thread: Files and history tab
- **Commit / branch / PR:** ac6eb53ced8d8a103c33612a5ddc0b5e3bb07973 / claude/project-thread-1y6zcp
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

The new Files and history page (redesign R4, V5) on top of the Go node's file history (NODE-SPEC 9.2, PR 581): core file_history.rs (copy id pattern, fixed URLs, allow-listed and clamped parsing), the file_history command, Files.tsx and two smoke checks, plus every other desktop check.

## How it was run

bash files-tests.sh: core and shell fmt, clippy -D warnings and tests; tsc; node unit tests; vite build; Playwright UI smoke with mocked IPC (light and dark).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 17, failed 0, skipped 0 (packages); exit code 0; duration 27.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

From the repository root: bash projects/input/files-tests.sh.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/files-light.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/files-tests.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_130550Z_desktop_ac6eb53`
