# 2026-11-12_114434Z_volunteer-compare_01a5ee9 — Comparison harness unit tests (error codes, paced sequential chats)

- **Date (UTC) / duration:** 2026-11-12T11:44:34Z / 5.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 01a5ee94ba26a7a0acdeb0d4feeed2925faa43c9 / claude/project-thread-zbymsc
- **Area / components under test:** volunteer-compare (unit test)
- **Machine:** cloud container

## What was tested and why

scripts/test_volunteer_compare.py: the error label carries the gateway's error code, the code filter drops free text from untrusted answers, the answer-shape summary copies no text, the option range check, and the paced sequential loop against a fake HTTPS gateway with a per-key token bucket.

## How it was run

python3 -I scripts/test_volunteer_compare.py -v (standard library and openssl for a throwaway certificate).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped 0 (tests); exit code 0; duration 5.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `01a5ee94ba26` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_114434Z_volunteer-compare_01a5ee9`
