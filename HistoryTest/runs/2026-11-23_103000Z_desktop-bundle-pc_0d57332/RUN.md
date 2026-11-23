# 2026-11-23_103000Z_desktop-bundle-pc_0d57332 — PC re-run after the Windows fixes: core tests and bundled setup live test

- **Date (UTC) / duration:** 2026-11-23T10:30:00Z / not recorded
- **Requested by / task or thread:** Bundle compose files into the volunteer app
- **Commit / branch / PR:** 0d57332b / 632
- **Area / components under test:** desktop-bundle-pc (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Same as the b043ee2 run, on 0d57332b, which removes the Windows unused_mut warning and shows setup_dir with backslashes.

## How it was run

bs2-run.cmd hidden: tar of 0d57332b (now with LICENSE), core cargo test, bundle_live with --windows-auto against Docker Desktop and Git Bash, then the app half.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs\bs2-*.txt` on 2026-11-23T10:38:29Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

core cargo test exit 0, 21 suites ok, no warnings. bundle_live passed: 782 written, setup_dir D:\...\deploy\volunteer, setup.sh exit 0 with 'windows-skipped: kvm-missing', P2P_WINDOWS_AUTO=1, keys written; second install wrote 0. npm ci/test/fmt 0. clippy/tauri test/release failed again on a harness gap: NOTICE (also a Tauri bundle resource) was not in the test tarball. The app half is re-run as bs3.

passed 5, failed 3, skipped not counted.

## Failures and analysis

Tauri build script: resource path ..\..\..\NOTICE doesn't exist (test tarball only).

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `0d57332b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/bs2/bs2-app.txt`: log of the run
- `logs/bs2/bs2-core.txt`: log of the run
- `logs/bs2/bs2-run.cmd`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_103000Z_desktop-bundle-pc_0d57332`
