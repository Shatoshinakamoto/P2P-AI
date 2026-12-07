# 2026-12-07_112609Z_node-go_ca138bc — Go node swarm tests after the layers fix

- **Date (UTC) / duration:** 2026-12-07T11:26:09Z / 3.1 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ca138bc25fe020240cc863ee7092a9ff5abdd05b / claude/project-thread-hkmdqq
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Node swarm record now carries layers; parser bounds checked

## How it was run

go test -run 'Swarm|Native' in internal/node

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 1 (tests); exit code 0; duration 3.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ca138bc25fe0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_112609Z_node-go_ca138bc`
