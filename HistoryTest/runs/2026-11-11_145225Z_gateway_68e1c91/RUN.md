# 2026-11-11_145225Z_gateway_68e1c91 — Go gateway: full test suite after merging main into the experience sharing branch (ADR-023 slice S3)

- **Date (UTC) / duration:** 2026-11-11T14:52:25Z / 113.8 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 68e1c914c1b17fdea3a0f0afedda3c9e45935ae6 / claude/project-thread-wray30
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Same suite as run 2026-11-11_144844Z_gateway_ca68b30, repeated on the merge of origin/main (write guard, model list filter by requirements and other changes) into the branch, to show experience sharing and the rest of the gateway still pass together.

## How it was run

go test ./... -race -count=1 in P2P-AI-Gateways/Go on a cloud Linux container; hubs and members are real gateway instances in one process over loopback TLS; nodes are the package's fakes.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 113.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `68e1c914c1b1` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_145225Z_gateway_68e1c91`
