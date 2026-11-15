# 2026-11-15_154419Z_volunteer_ec2609c — Cloud tests for the hardware profile PC-run fixes

- **Date (UTC) / duration:** 2026-11-15T15:44:19Z / 45.5 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** ec2609cea9b7cf9bc57798f44110459753675b98 / 493
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

Volunteer setup tests and the Go node suite after the restart, model name, pool size and embedding auto-load fixes.

## How it was run

test_volunteer_hardware.py, test_volunteer_ollama_pick.py, test_ollama_guard.py, test_volunteer_options.py, test_volunteer_roles.py, test_volunteer_compare.py; go vet and go test for P2P-AI-Nodes/Go.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 69, failed 0, skipped 0 (tests); exit code 0; duration 45.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ec2609cea9b7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_154419Z_volunteer_ec2609c`
