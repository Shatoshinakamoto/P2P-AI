# 2026-11-15_075017Z_node-go_55cbe5b — Go node suite (unchanged code, protocol check)

- **Date (UTC) / duration:** 2026-11-15T07:50:17Z / 35.1 s
- **Requested by / task or thread:** Node routing: instant pickup and measured start latency (enterprise-release thread)
- **Commit / branch / PR:** 55cbe5b2189dfa6744a8aa47b2e53cc0618dc517 / local/instant-pickup
- **Area / components under test:** node-go (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

All Go node packages: the Go node already had instant pickup; run to confirm nothing on the branch broke it.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped 3 (packages); exit code 0; duration 35.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `55cbe5b2189d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_075017Z_node-go_55cbe5b`
