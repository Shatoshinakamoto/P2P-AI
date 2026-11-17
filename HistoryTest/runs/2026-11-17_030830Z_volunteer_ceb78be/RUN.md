# 2026-11-17_030830Z_volunteer_ceb78be — PC dk17: website overlay after the profile fix

- **Date (UTC) / duration:** 2026-11-17T03:08:30Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ceb78beb / not recorded
- **Area / components under test:** volunteer (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

setup.ps1 --role gateway --website --website-admin-email [REDACTED:email] --force; health, inference health, listening address, website log

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

setup exit 0 (the probe step that failed in dk16 passes); website and gateway healthy; /api/health ok; /api/health/inference reaches the gateway (gateway ok; nodes and models fail as expected with no node); port 3000 listens on 127.0.0.1 only

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

Website opt-in checkbox; check the dk16 fix

## How to reproduce

Check out commit `ceb78beb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk17-site.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_030830Z_volunteer_ceb78be`
