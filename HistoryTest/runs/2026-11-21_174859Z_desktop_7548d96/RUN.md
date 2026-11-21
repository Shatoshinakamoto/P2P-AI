# 2026-11-21_174859Z_desktop_7548d96 — Desktop app follows the container engine: core, shell and webview checks

- **Date (UTC) / duration:** 2026-11-21T17:48:59Z / 6.1 s
- **Requested by / task or thread:** thread: Docker/Podman instead of WSL (W3)
- **Commit / branch / PR:** 7548d96e62d471e4ac524a6f518d61f43f4b529c / 609
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

W3: core/src/engine.rs allow-list and order, .env read-back of the engine option, the Tauri shell compiling and lint-clean with engine_for, the host line naming Docker or Podman.

## How it was run

bash w3-tests.sh (cargo test in core and the shell, cargo clippy -D warnings, tsc --noEmit, node --test). Linux, GTK/WebKit dev packages from Ubuntu for the shell build. No engine was started; the app was not clicked through.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 6.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash /tmp/claude-0/-home-user/04042fab-1c56-5639-89c5-f2f45ae958b8/scratchpad/w3-tests.sh from the repository root

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_174859Z_desktop_7548d96`
