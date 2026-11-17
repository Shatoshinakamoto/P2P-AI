# 2026-11-17_090655Z_desktop_dc53265 — Connectivity page: core, shell, UI tests and smoke (ADR-026 phase 5)

- **Date (UTC) / duration:** 2026-11-17T09:06:55Z / 20.6 s
- **Requested by / task or thread:** NAT traversal thread, phase 5
- **Commit / branch / PR:** dc532651caea80dd3e19352bf94ed21d5f765e5a / claude/project-thread-vldxj2
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

The new connectivity module (env allow-lists, natcheck arguments and parser, address masking, agent log parser), the reach_status and nat_check Tauri commands, and the Connectivity page (public STUN opt-in, hidden public address, hostile text stays text).

## How it was run

cargo fmt/clippy/test in core and the Tauri shell, tsc, vitest, vite build, Playwright UI smoke with mocked IPC and a screenshot.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 17, failed 0, skipped 0 (packages); exit code 0; duration 20.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `dc532651caea` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_090655Z_desktop_dc53265`
