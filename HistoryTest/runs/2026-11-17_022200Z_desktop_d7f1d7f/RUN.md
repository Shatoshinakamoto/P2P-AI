# 2026-11-17_022200Z_desktop_d7f1d7f — PC window check: save a gateway setting, Start, the running gateway gets it

- **Date (UTC) / duration:** 2026-11-17T02:22:00Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** d7f1d7f9 / not recorded
- **Area / components under test:** desktop (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

Gateway settings Save to this setup against a real gateway on the PC: save, refusal of a compose-managed setting, Start, the container's environment, Remove. Also the dk13 attempt whose finding led to the overlay fix.

## How it was run

Release exe dk14 driven with screen control during Pheonix's break, typed key by key; docker inspect filtered to two names

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `d7f1d7f9` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/win/dk14-env.txt`: log of the run
- `logs/win/window-check.md`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_022200Z_desktop_d7f1d7f`
