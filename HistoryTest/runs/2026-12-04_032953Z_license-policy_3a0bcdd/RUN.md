# 2026-12-04_032953Z_license-policy_3a0bcdd — license_policy reference rules: restriction bits, project policy, multi-stage jobs, SPDX parser, detection (Pass 10, ADR

- **Date (UTC) / duration:** 2026-12-04T03:29:53Z / 0.1 s
- **Requested by / task or thread:** Pass 10 ADR-054
- **Commit / branch / PR:** 3a0bcddf1b724c305f4386a854cdee209c64869c (plus uncommitted changes) / 658
- **Area / components under test:** license-policy (unit test)
- **Machine:** cloud container

## What was tested and why

25 unit tests: fail-closed defaults, NO_HOST always forbidden, commercial refuses non-commercial, same-family trap (qwen2.5:3b vs 7b), copyleft suggests strict-open without defaulting, SPDX AND/OR semantics and bounded parser, multi-stage job join, M/M/1 factor, Dice/bigram detection incl. word-scrambling and ambiguity, directory detection with symlink and size refusal. Mutation check: 5/5 mutants killed.

## How it was run

python3 -I scripts/test_license_policy.py (standard library only)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 25, failed 0, skipped 0; exit code 0; duration 0.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `3a0bcddf1b72` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-04_032953Z_license-policy_3a0bcdd`
