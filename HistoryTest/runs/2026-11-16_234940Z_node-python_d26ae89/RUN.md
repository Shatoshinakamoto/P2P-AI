# 2026-11-16_234940Z_node-python_d26ae89 — Python node suite with gateway_dial and relays in discovery entries

- **Date (UTC) / duration:** 2026-11-16T23:49:40Z / 150.7 s
- **Requested by / task or thread:** TandemForge interop thread, phase 3
- **Commit / branch / PR:** d26ae899a1d7089ca64e489fd6479bbec686253c / claude/project-thread-c44h2m
- **Area / components under test:** node-python (unit test)
- **Machine:** cloud container

## What was tested and why

The whole P2P-AI Python node test suite at d26ae89, including 15 new tests in tests/test_gateway_dial.py: only loopback gateway_dial values, https and no discovery auto required, TLS with host name, CA and pin checked end to end through a plain TCP forwarder (the forwarder never sees clear text), wrong name or pin refused; plus discovery entries carrying relays.

## How it was run

Python 3.13 venv with cryptography and pytest; openssl CLI for the throwaway certificates.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 869, failed 0, skipped 7; exit code 0; duration 150.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Python && python -m pytest -q tests

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_234940Z_node-python_d26ae89`
