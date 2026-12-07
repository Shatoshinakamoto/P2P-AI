# 2026-12-07_081944Z_gateway_d4042de — W2 PR head on main 905cf08a: gateway, Go node, desktop core suites + tsc (cloud)

- **Date (UTC) / duration:** 2026-12-07T08:19:44Z / not recorded
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** d4042deb95f5b04580f42a0c516e46cf7f08f125 / claude/project-thread-vvj6e2 (W2 PR)
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

All W2 changes rebased onto main 905cf08a

## How it was run

go vet + go test -count=1 ./internal/gateway/; go vet ./... + go test -count=1 ./... (Go node); cargo fmt --check + cargo test (desktop core); npm run check (desktop app)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

gateway ok 141.2s; Go node 13 packages ok; desktop core 184/184; tsc pass

passed 199, failed 0, skipped not counted.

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
- `logs/w2c-core.log`: log of the run
- `logs/w2c-gw.log`: log of the run
- `logs/w2c-node.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_081944Z_gateway_d4042de`
