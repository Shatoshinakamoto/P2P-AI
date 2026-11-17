# 2026-11-17_091524Z_gateway_babbfc1 — Go gateway module, full suite after the schema fix (Go 1.27.4)

- **Date (UTC) / duration:** 2026-11-17T09:15:24Z / 101.1 s
- **Requested by / task or thread:** Plan universal accounts across gateways
- **Commit / branch / PR:** babbfc1340728b866685f65d899a701c1c1922f5 / claude/project-thread-xj1lbo
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go gateway module after account-token auth and the go1.27.4 pin; re-run after the previous run (2026-11-17_091233Z) failed TestConfigSchemaMatchesConfig and TestAdminPageCatchUp.

## How it was run

go test -count=1 ./... in P2P-AI-Gateways/Go with the go.mod toolchain (go1.27.4).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 2 (packages); exit code 0; duration 101.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `babbfc134072` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091524Z_gateway_babbfc1`
