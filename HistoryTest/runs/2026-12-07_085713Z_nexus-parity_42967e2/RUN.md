# 2026-12-07_085713Z_nexus-parity_42967e2 — NR-8 parity gate script: native pin (runtime_model + runtime_digest)

- **Date (UTC) / duration:** 2026-12-07T08:57:13Z / 6.4 s
- **Requested by / task or thread:** W1 NEXUS runtime thread (NR-8)
- **Commit / branch / PR:** 42967e2faa1df6291b4fde00dc6b61a2b0b8f7e5 / claude/project-thread-hkmdqq
- **Area / components under test:** nexus-parity (unit test)
- **Machine:** cloud container

## What was tested and why

scripts/test_nexus_parity_gate.py after NR-8: run records the runtime container digest, add writes the native pin, list validation (both-or-neither, shapes, duplicates incl. runtime_digest), shared vectors incl. valid-native-pin.json and invalid-native-half.json.

## How it was run

python3 scripts/test_nexus_parity_gate.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 26, failed 0, skipped 0 (tests); exit code 0; duration 6.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `42967e2faa1d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_085713Z_nexus-parity_42967e2`
