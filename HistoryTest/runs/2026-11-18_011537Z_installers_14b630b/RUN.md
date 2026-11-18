# 2026-11-18_011537Z_installers_14b630b — v0.1.0 release build and sign of desktop app and IDE (upload pending tag push)

- **Date (UTC) / duration:** 2026-11-18T01:15:37Z / not recorded
- **Requested by / task or thread:** Ship signed installers and releases
- **Commit / branch / PR:** 14b630bb / not recorded
- **Area / components under test:** installers (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Real release build from tagged main of both apps, signing and verify; trivy scan of the Linux builder image

## How it was run

release-pc.ps1 -Stage build; -Stage sign -FromEnv; trivy image (pinned 0.76.1)

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `14b630bb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/rel010.txt`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-18_011537Z_installers_14b630b`
