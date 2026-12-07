# 2026-12-07_111953Z_gateway-schedules_63bde32 — Schedules + ratings targeted tests, cron fuzz 20 s, govulncheck, API docs check

- **Date (UTC) / duration:** 2026-12-07T11:19:53Z / 67.5 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 63bde32cb329b10b294539d09bcde2c1d85579a3 (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway-schedules (unit test)
- **Machine:** cloud container

## What was tested and why

TestSchedule*, TestFeedback*, TestCleanComment verbose; FuzzParseCron 20 s; govulncheck ./...; scripts/check_api_docs.py (2 pre-existing misses on main: /v1/member/coord, node /v1/embeddings)

## How it was run

go test -v -run ...; go test -fuzz; govulncheck

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 46, failed 0, skipped 0 (tests); exit code 1; duration 67.5 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `63bde32cb329` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_111953Z_gateway-schedules_63bde32`
