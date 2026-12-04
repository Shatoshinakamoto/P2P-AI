# 2026-12-04_010723Z_capacity-model_fea64e6 — capacity_model sections 18-23 (agent Amdahl, KV migration, queueing, sketches, energy, Hedge)

- **Date (UTC) / duration:** 2026-12-04T01:07:23Z / 5.0 s
- **Requested by / task or thread:** Pass 9 ADR-053
- **Commit / branch / PR:** fea64e6acdd2efdde1770f879f914cf2ad52e0a1 (plus uncommitted changes) / 658
- **Area / components under test:** capacity-model (unit test)
- **Machine:** cloud container

## What was tested and why

48 unit tests incl. Pass9Tests: Amdahl reproduces TDS 1.41/0.94 within 0.011, draft slows uncached agent steps, KV break-even formula, Mamba fixed state, P-K/Kingman/Cobham with Kleinrock conservation, Bloom/Count-Min/HLL sizes, energy batch scaling, Hedge bound; generated calculations.md is current.

## How it was run

python3 -I scripts/test_capacity_model.py (standard library only)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 48, failed 0, skipped 0 (tests); exit code 0; duration 5.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `fea64e6acdd2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-04_010723Z_capacity-model_fea64e6`
