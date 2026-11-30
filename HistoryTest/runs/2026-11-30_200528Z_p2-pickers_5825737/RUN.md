# 2026-11-30_200528Z_p2-pickers_5825737 — ADR-037 P2: engine and Windows jobs pickers, Codex runner panel (cloud)

- **Date (UTC) / duration:** 2026-11-30T20:05:28Z / 35.0 s
- **Requested by / task or thread:** Claude (thread: Plan desktop app config and gateway sandbox sharing)
- **Commit / branch / PR:** 58257375249a7bb12d4badf56675e0a8a0d14764 / claude/project-thread-1nk409
- **Area / components under test:** p2-pickers (unit test)
- **Machine:** cloud container

## What was tested and why

setup.sh --windows-jobs (allow-list, refusals, overlays, .env), options.json groups and requires, desktop core winjobs.rs and readback, Tauri shell build + clippy, app model tests and type check

## How it was run

bash /tmp/claude-0/p2tests.sh <repo>: Python volunteer tests with stub engines (no Docker), cargo test/clippy for core and the Tauri shell (GTK/WebKit dev packages installed in the container), npm test, tsc

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 273, failed 0, skipped 0; exit code 0; duration 35.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash scripts/... see command.txt; on Windows: build winbox-bin, choose Codex sandbox, Set up, Start runner

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_200528Z_p2-pickers_5825737`
