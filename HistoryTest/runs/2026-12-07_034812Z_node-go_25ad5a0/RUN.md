# 2026-12-07_034812Z_node-go_25ad5a0 — Go node vet + tests (ADR-039 M4: join-file role, upstream states)

- **Date (UTC) / duration:** 2026-12-07T03:48:12Z / 50.7 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 25ad5a089dfc5530381723beec7d0aeb7ecff145 / claude/project-thread-b9erpn
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Join-file role and slot invitations (joinfile_test.go), Scheduler.States (scheduler_test.go), whole Go node

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 7 (packages); exit code 0; duration 50.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `25ad5a089dfc` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_034812Z_node-go_25ad5a0`
