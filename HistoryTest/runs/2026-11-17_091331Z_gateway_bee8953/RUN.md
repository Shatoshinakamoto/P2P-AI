# 2026-11-17_091331Z_gateway_bee8953 — Go gateway and contextpool unit tests (web_search, docs_lookup, large-repo test skipped)

- **Date (UTC) / duration:** 2026-11-17T09:13:31Z / 100.5 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** bee89530dcc39d515c415935b6848facaf4af4c0 / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Full gateway and contextpool packages with the new net_lookup tools

## How it was run

go test in P2P-AI-Gateways/Go, Go 1.27.4

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (packages); exit code 0; duration 100.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `bee89530dcc3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091331Z_gateway_bee8953`
