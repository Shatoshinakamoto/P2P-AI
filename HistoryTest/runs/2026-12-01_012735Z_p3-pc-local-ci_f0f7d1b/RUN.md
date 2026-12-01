# 2026-12-01_012735Z_p3-pc-local-ci_f0f7d1b — local-ci on the owner's PC for PR 643 head f0f7d1bc

- **Date (UTC) / duration:** 2026-12-01T01:27:35Z / not recorded
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** f0f7d1bc / PR 643
- **Area / components under test:** p3-pc-local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Scheduled local checks (test-all, desktop, volunteer-setup-ps1, scripts)

## How it was run

PC scheduled task 'P2P-AI local checks' (scripts/local_ci.py once); commit statuses local-ci/*

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

3 of 4 checks passed (desktop passed after 573b6eae); test-all FAIL at step 2 after 3m14s: Gateway Go package internal/gateway failed TestSandboxConfig ('local: refused: GATEWAY_SANDBOX_SOCKET must be a clean absolute path of at most 99 bytes') and TestBuiltinSandboxAttaches ('the built-in node did not attach').

passed 3, failed 1, skipped not counted.

## Failures and analysis

Windows only: filepath.IsAbs refuses '/run/...' on Windows, and the node's sandbox_socket rule (must start with '/') refused the C:\ temp socket the test used. Fixed in 9781b685 (run 2026-12-01_012928Z_p3b-windows-fix_9781b68).

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `f0f7d1bc` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_012735Z_p3-pc-local-ci_f0f7d1b`
