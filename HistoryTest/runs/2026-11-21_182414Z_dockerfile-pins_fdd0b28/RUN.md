# 2026-11-21_182414Z_dockerfile-pins_fdd0b28 — Dockerfile pin check after skipping HistoryTest and pinning the two TEST ONLY images

- **Date (UTC) / duration:** 2026-11-21T18:24:14Z / 1.3 s
- **Requested by / task or thread:** Housekeeper
- **Commit / branch / PR:** fdd0b28bbe1984506ab24615eb498bb40543d483 (plus uncommitted changes) / claude/project-thread-0kt5oi
- **Area / components under test:** dockerfile-pins (scan test)
- **Machine:** cloud container

## What was tested and why

check-dockerfile-pins.py over the repository plus its unit tests. On main it failed with 10 violations (8 in archived HistoryTest inputs, D2 in Dockerfile.netem, D3 in Dockerfile.punch-test).

## How it was run

python3 scripts/check-dockerfile-pins.py && pytest -q scripts/test_check_dockerfile_pins.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `fdd0b28bbe19` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_182414Z_dockerfile-pins_fdd0b28`
