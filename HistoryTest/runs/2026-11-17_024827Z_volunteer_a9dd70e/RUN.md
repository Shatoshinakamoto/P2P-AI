# 2026-11-17_024827Z_volunteer_a9dd70e — PC dk16: website overlay for real (Gateway role, --website)

- **Date (UTC) / duration:** 2026-11-17T02:48:27Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** a9dd70e8 / not recorded
- **Area / components under test:** volunteer (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

setup.ps1 --role gateway --website --website-admin-email [REDACTED:email] --force in the dk7 test copy; website health, inference health through the gateway, listening address, website log

## How it was run

D:\p2p-ai-ci\dk16-build.cmd run hidden; log logs\dk16-site.txt

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Website built and healthy; /api/health ok; /api/health/inference reached the gateway (gateway ok; nodes and models fail as expected for a gateway with no node); port 3000 listens on 127.0.0.1 only; admin password not printed. setup exited 4 at the probe step: 'service website depends on undefined service gateway' (with --profile probe the gateway profile is off).

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

setup exit 4 at the isolation probe step; fixed in ceb78beb (website gets profiles: [gateway]), checked in the cloud in run 2026-11-17_030600Z_volunteer_9a7ed61 and again on the PC in dk17. The app build half of dk16 never ran: its relative log path pointed into the folder the first half cd'd into.

## Verdict: partial

Pheonix chose the opt-in Website checkbox

## How to reproduce

Check out commit `a9dd70e8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk16-site.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_024827Z_volunteer_a9dd70e`
