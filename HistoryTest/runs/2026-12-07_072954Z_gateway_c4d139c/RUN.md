# 2026-12-07_072954Z_gateway_c4d139c — W2 NR-10 follow-ups: foreman test runs + shard pairing; full gateway and Go node suites (cloud)

- **Date (UTC) / duration:** 2026-12-07T07:29:54Z / not recorded
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** c4d139c19248e15d2d6df82ecec637f345c1f3ec / w2-local (next PR after 669)
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Grant-scoped foreman test runs (gateway foreman_tests.go, node run_tests tool), foreman shard pairing (foreman_pairing.go), routing_presets comment; full gateway package and all Go node packages

## How it was run

go vet + go test -count=1 ./internal/gateway/ (P2P-AI-Gateways/Go); go vet ./... + go test -count=1 ./... (P2P-AI-Nodes/Go)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

gateway ok 133.1s; node: 12 test packages ok

passed 13, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Run the commands above at this commit

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/w2-gw.log`: log of the run
- `logs/w2-node.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_072954Z_gateway_c4d139c`
