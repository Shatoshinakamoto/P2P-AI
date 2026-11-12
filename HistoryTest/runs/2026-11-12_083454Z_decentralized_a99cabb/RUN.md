# 2026-11-12_083454Z_decentralized_a99cabb — All decentralized suites via run.mjs test

- **Date (UTC) / duration:** 2026-11-12T08:34:54Z / 38.5 s
- **Requested by / task or thread:** Decentralized-discovery-thread
- **Commit / branch / PR:** a99cabb163453c8789fe89ab1263f2c8761765d5 / claude/project-thread-placvl
- **Area / components under test:** decentralized (unit test)
- **Machine:** cloud container

## What was tested and why

protocol, directory (incl. new Go-advert vector test), gateway, web test suites through the new run script

## How it was run

node decentralized/run.mjs test in the cloud container after setup-equivalent builds

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 67, failed 0, skipped 0 (packages); exit code 0; duration 38.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a99cabb16345` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_083454Z_decentralized_a99cabb`
