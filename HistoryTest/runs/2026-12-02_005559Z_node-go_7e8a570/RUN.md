# 2026-12-02_005559Z_node-go_7e8a570 — Go node full suite with the Nexus parity pass list reader (ADR-038 E3)

- **Date (UTC) / duration:** 2026-12-02T00:55:59Z / 42.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 7e8a57070dc9c40fa53543c8af5130a3ac62e991 / claude/project-thread-o4myjw
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Go node vet and every package test, including nexus_parity_test.go (shared vectors, strict parsing, exact match, bad file stops start, capabilities parity_models)

## How it was run

go vet ./... && go test ./... -count=1 in P2P-AI-Nodes/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 7 (packages); exit code 0; duration 42.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `7e8a57070dc9` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_005559Z_node-go_7e8a570`
