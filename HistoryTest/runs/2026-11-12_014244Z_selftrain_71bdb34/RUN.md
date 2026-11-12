# 2026-11-12_014244Z_selftrain_71bdb34 — Idle evaluation jobs, Go gateway with Go node, native, after the Windows changes to the script

- **Date (UTC) / duration:** 2026-11-12T01:42:44Z / 71.8 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 71bdb34ed22434611c9bc6eb12b572fdbbc68a77 / not recorded
- **Area / components under test:** selftrain (e2e test)
- **Machine:** cloud container

## What was tested and why

The end-to-end script after its Windows changes (child environment with SYSTEMROOT and the profile and temp variables in the work folder on Windows, .exe names, SKIP for the mode check there). On Linux none of these branches is taken, so this run checks that nothing changed for Linux.

## How it was run

python3 scripts/selftrain_e2e.py on the cloud runner (Go gateway and Go node built from the checkout, test-only mock Ollama, all on 127.0.0.1).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 18, failed 0, skipped not counted; exit code 0; duration 71.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `71bdb34ed224` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_014244Z_selftrain_71bdb34`
