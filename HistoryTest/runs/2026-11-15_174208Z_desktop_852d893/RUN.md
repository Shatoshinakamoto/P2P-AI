# 2026-11-15_174208Z_desktop_852d893 — Desktop app Node view: TypeScript view checks and the Rust core

- **Date (UTC) / duration:** 2026-11-15T17:42:08Z / 3.5 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 852d893f4d9ffbe9a24da37627b05ad6c4f7d42e (plus uncommitted changes) / desktop-core
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

The Node view's TypeScript (type check, model tests against the real options.json, production build, npm audit) and the Rust core again. The Tauri shell itself cannot be compiled in the cloud (no webkit2gtk); only rustfmt and a dependency check were run for it.

## How it was run

npm ci; npm run check (tsc 7.0.2); npm test (node --test, 6 tests); npm run build (vite 8.3.8); npm audit; cargo test in P2P-AI-Desktop/core; rustfmt --check on src-tauri. OSV.dev check of the 420 crates locked for the shell: glib 0.18.5 (RUSTSEC-2024-0429) and proc-macro-error 1.0.4 (RUSTSEC-2024-0370), both from Tauri's Linux GTK 3 stack, logged as an accepted risk.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0 (packages); exit code 0; duration 3.5 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: partial

The command ended with exit code 0.

## How to reproduce

Check out commit `852d893f4d9f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_174208Z_desktop_852d893`
