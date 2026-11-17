# 2026-11-17_200909Z_release_325d395 — release.py tests: multi-arch verify checks SBOM per platform, not on the index

- **Date (UTC) / duration:** 2026-11-17T20:09:09Z / 0.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 325d395f2a3856278dd3eb5e3d33b4c1ddbb4f4f (plus uncommitted changes) / not recorded
- **Area / components under test:** release (unit test)
- **Machine:** cloud container

## What was tested and why

PC verify-3 failed: verify --images wanted an SPDX attestation on the multi-arch index, which publish only attests per platform. Fixed verify; new tests.

## How it was run

python3 -m unittest scripts/test_release.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 43, failed 0, skipped 0; exit code 0; duration 0.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `325d395f2a38` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_200909Z_release_325d395`
