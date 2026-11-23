# 2026-11-23_101253Z_desktop-bundle-pc_b043ee2 — PC: core tests, bundled setup extracted and run with Docker Desktop, Windows app build

- **Date (UTC) / duration:** 2026-11-23T10:12:53Z / not recorded
- **Requested by / task or thread:** Bundle compose files into the volunteer app
- **Commit / branch / PR:** b043ee2c / 632
- **Area / components under test:** desktop-bundle-pc (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Checks on Windows 11 (MSVC) that build.rs embeds the 782 setup files, that the extracted setup.sh runs from %APPDATA%-style data folder against real Docker Desktop with --windows-auto, and that a second install leaves setup's keys alone; then the Tauri shell checks and the release build.

## How it was run

bs1-run.cmd started hidden: tar of the branch, cargo test in P2P-AI-Desktop/core, P2P_BUNDLE_LIVE_DIR=D:\p2p-ai-ci\bs1\data\p2p-ai cargo test --test bundle_live -- --ignored with Git Bash, npm ci/test, cargo fmt/clippy/test in src-tauri, npm run release.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs\bs1-*.txt` on 2026-11-23T10:23:39Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

core cargo test: all suites ok (78 lib + integration tests, 0 failed). bundle_live: 1 passed in 74 s; install wrote 782 files, setup.sh exit 0, printed 'setup: windows-skipped: kvm-missing' (this Docker Desktop has no /dev/kvm), .env has P2P_WINDOWS_AUTO=1, secrets admin_key/enroll_token/signing_key written; second install wrote 0, unchanged 782. npm ci 0, npm test 0, fmt 0. clippy, tauri test and release failed: the test tarball lacked the repository LICENSE that tauri.conf.json bundles (harness error, not the product). Two Windows-only findings fixed in 0d57332b: unused_mut warning in bundle.rs make_dir, and setup_dir shown with a mixed separator. setup_bundle.py check failed because the tarball is not a git checkout (expected; checked in the cloud).

passed 2, failed 3, skipped not counted.

## Failures and analysis

clippy/tauri test/release exit 101/101/1: resource path ..\..\..\LICENSE doesn't exist (LICENSE left out of the test tarball). Re-run as bs2 with LICENSE.

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `b043ee2c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/bs1/bs1-app.txt`: log of the run
- `logs/bs1/bs1-core.txt`: log of the run
- `logs/bs1/bs1-run.cmd`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_101253Z_desktop-bundle-pc_b043ee2`
