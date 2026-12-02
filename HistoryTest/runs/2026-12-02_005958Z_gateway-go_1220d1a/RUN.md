# 2026-12-02_005958Z_gateway-go_1220d1a — Go gateway full suite with the Nexus parity pass list (ADR-038 E3)

- **Date (UTC) / duration:** 2026-12-02T00:59:58Z / 130.6 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 1220d1afb8bc94da69cd1728382855fedb6fef21 / claude/project-thread-o4myjw
- **Area / components under test:** gateway-go (unit test)
- **Machine:** cloud container

## What was tested and why

Go gateway vet and every package test, including nexus_parity_test.go (shared vectors, claims confirmed only by the gateway's list, bad file stops start, status) and the config schema check

## How it was run

go vet ./... && go test ./... -count=1 in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 2 (packages); exit code 0; duration 130.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `1220d1afb8bc` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_005958Z_gateway-go_1220d1a`
