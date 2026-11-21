# 2026-11-21_121500Z_stun_e2b05f6 — ADR-032 phase 1: setup STUN servers and Use TandemForge template

- **Date (UTC) / duration:** 2026-11-21T12:15:00Z / 48.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** e2b05f69a72ac8a03d1c67c899f624cd510c1e0e / not recorded
- **Area / components under test:** stun (unit test)
- **Machine:** cloud container

## What was tested and why

setup.sh --stun-servers, options presets (Python checker, Rust core, TS view), connectivity.rs STUN list, Connectivity and Setup pages in headless Chromium, compose overlay render, p2preach/p2pegress tests

## How it was run

/tmp stun-tests.sh (all suites, cloud container)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 29, failed 0, skipped 0 (tests); exit code 0; duration 48.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `e2b05f69a72a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/connectivity-light.png`: other evidence
- `artifacts/setup-stun-template-light.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_121500Z_stun_e2b05f6`
