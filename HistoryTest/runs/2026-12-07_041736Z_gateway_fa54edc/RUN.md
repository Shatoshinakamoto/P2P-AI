# 2026-12-07_041736Z_gateway_fa54edc — NR-11: shared boards past the eighth now sync (rotating window), full gateway suite

- **Date (UTC) / duration:** 2026-12-07T04:17:36Z / 145.9 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** fa54edc4d485c046c92ba57fded95a9376fa6424 (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Before this fix a member synced only its first 8 shared boards by name; boards 9 and later never reached the hub. syncBoards now rotates a window of 8 through the sorted list. TestSharedBoardsPastTheEighthSync (19 boards, 3 calls) fails without the fix and passes with it. The full gateway and syncfabric suites check nothing else broke.

## How it was run

go vet ./... ; go test -count=1 -v -run PastTheEighth ./internal/gateway/ ; go test -count=1 ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 0 (tests); exit code 0; duration 145.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go vet ./... && go test -count=1 ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_041736Z_gateway_fa54edc`
