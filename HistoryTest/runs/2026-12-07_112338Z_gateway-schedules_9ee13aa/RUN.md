# 2026-12-07_112338Z_gateway-schedules_9ee13aa — Post-merge: Go gateway full suite + API docs check (schedules + ratings on top of main 124d7419)

- **Date (UTC) / duration:** 2026-12-07T11:23:38Z / 169.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 9ee13aa10c55a81a0824fb14442420ad7c85c0e9 / not recorded
- **Area / components under test:** gateway-schedules (unit test)
- **Machine:** cloud container

## What was tested and why

go vet + go test ./... of the Go gateway module after merging origin/main (E10 swarm grants), plus scripts/check_api_docs.py

## How it was run

go vet ./... && go test -count=1 ./...; python3 scripts/check_api_docs.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 0 (packages); exit code 0; duration 169.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9ee13aa10c55` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_112338Z_gateway-schedules_9ee13aa`
