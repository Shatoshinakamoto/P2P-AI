# 2026-11-18_041200Z_installers_14b630b — v0.1.0 draft upload of the desktop app and the IDE

- **Date (UTC) / duration:** 2026-11-18T04:12:00Z / not recorded
- **Requested by / task or thread:** Ship signed installers and releases
- **Commit / branch / PR:** 14b630bb / not recorded
- **Area / components under test:** installers (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Verify then upload both signed v0.1.0 releases to DRAFT GitHub releases

## How it was run

release-pc.ps1 -Stage upload -FromEnv -Root <rel-apps>

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped not counted.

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
- `results/summary.txt`: verdict, counts, exit code and duration
- `results/upload.txt`: result file

Check this folder: `python3 scripts/history_test.py verify 2026-11-18_041200Z_installers_14b630b`
