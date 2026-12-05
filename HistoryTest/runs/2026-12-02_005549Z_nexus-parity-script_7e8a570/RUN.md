# 2026-12-02_005549Z_nexus-parity-script_7e8a570 — nexus_parity_gate.py unit tests (fake engines, pass list rules)

- **Date (UTC) / duration:** 2026-12-02T00:55:49Z / 6.2 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 7e8a57070dc9c40fa53543c8af5130a3ac62e991 / claude/project-thread-o4myjw
- **Area / components under test:** nexus-parity-script (unit test)
- **Machine:** cloud container

## What was tested and why

ADR-038 E3 parity gate script: pass and every fail path, token and redirect handling, URL policy, pass-list rules, add, shared vectors

## How it was run

python3 -I scripts/test_nexus_parity_gate.py in the cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 24, failed 0, skipped 0 (tests); exit code 0; duration 6.2 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_005549Z_nexus-parity-script_7e8a570`
