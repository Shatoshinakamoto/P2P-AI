# 2026-11-12_124019Z_volunteer-compare_78481ae — Comparison harness unit tests with the scheduler explanation

- **Date (UTC) / duration:** 2026-11-12T12:40:19Z / 5.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 78481aec83896c3e71c856e6f4be1670740ffbf6 / claude/project-thread-zbymsc
- **Area / components under test:** volunteer-compare (unit test)
- **Machine:** cloud container

## What was tested and why

scripts/test_volunteer_compare.py after adding explain(): error labels, the error-code filter, the answer-shape summary, percentiles, option checks, the paced loop against a fake HTTPS gateway with a per-key limit, and the new ExplainTest (trimmed fields, numbers kept, at most three calls and entries, the admin key never in the report, odd answer shapes).

## How it was run

python3 -I scripts/test_volunteer_compare.py (Python standard library; openssl for the fake gateway's throwaway certificate)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 9, failed 0, skipped 0 (tests); exit code 0; duration 5.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `78481aec8389` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_124019Z_volunteer-compare_78481ae`
