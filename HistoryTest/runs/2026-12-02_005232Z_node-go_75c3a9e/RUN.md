# 2026-12-02_005232Z_node-go_75c3a9e — ADR-039 M1b upstream session + scheduler tests (race, x3)

- **Date (UTC) / duration:** 2026-12-02T00:52:32Z / 2.5 s
- **Requested by / task or thread:** Plan multi-gateway nodes and orchestrators / M1b
- **Commit / branch / PR:** 75c3a9ee04611fcff089fc503a977baa179a241a / claude/project-thread-b9erpn
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

New multi-upstream tests (config, executor keys, two mock gateways, main-first standby, copies outside main root) and the scheduler tests, race detector, 3 times

## How it was run

go test ./internal/node -run 'Sched|ValidateUpstream|Upstream|ExecKeys|ExecutorKeeps|TwoUpstreams|RunServes|MainFirstStandby' -race -count=3 -v

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 63, failed 0, skipped 0 (tests); exit code 0; duration 2.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `75c3a9ee0461` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_005232Z_node-go_75c3a9e`
