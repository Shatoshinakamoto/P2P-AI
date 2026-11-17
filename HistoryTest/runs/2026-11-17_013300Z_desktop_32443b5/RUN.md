# 2026-11-17_013300Z_desktop_32443b5 — Desktop app R2: real window check of every R2 page on the PC

- **Date (UTC) / duration:** 2026-11-17T01:33:00Z / not recorded
- **Requested by / task or thread:** desktop redesign R2 window check
- **Commit / branch / PR:** 32443b5b / 512
- **Area / components under test:** desktop (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

Every R2 page in the real Windows window against a real gateway started from the app: Home, Gateway overview, Live jobs, Toolkit calls, Model catalog, Why this node?, Missions, Federation, Experimental, Gateway settings (with the check), Audit log, Containers and logs, Start and Stop, dark theme.

## How it was run

Release exe of dk10 on the PC, setup folder = the dk7 test copy of deploy/volunteer (Gateway role); driven with screen control while Pheonix was on a break. Steps and findings in the log.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

18 of 21 steps passed; 3 findings (Home not refreshed after header Start, header buttons wrap, Why this node? wording with no nodes), all three fixed in 02be839e and covered by the UI smoke run 2026-11-17_013706Z_desktop_02be839.

passed 18, failed 3, skipped not counted.

## Failures and analysis

The three findings above; no crash, no CSP or IPC error; every gateway call answered.

## Verdict: partial

three UI findings, fixed in the next commit; the fixes themselves were checked in the cloud, not yet in the PC window

## How to reproduce

Build the app at 32443b5b, open a Gateway-role deploy/volunteer folder, press Start and walk the pages in the order of the log.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/r2-window.md`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_013300Z_desktop_32443b5`
