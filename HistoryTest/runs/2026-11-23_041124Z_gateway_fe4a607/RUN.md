# 2026-11-23_041124Z_gateway_fe4a607 — PC full Go gateway suite, second run: 1 failure (git_commit on a read-only node)

- **Date (UTC) / duration:** 2026-11-23T04:11:24Z / not recorded
- **Requested by / task or thread:** roadmap rank 5/6 thread
- **Commit / branch / PR:** fe4a6074 / claude/project-thread-2jylpu (PR 626)
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run on the PC after the fixes for the first run's 6 failures (git_commit gated on the node's delta feature, test lists, test data).

## How it was run

D:\p2p-ai-ci\run-gc2.cmd: shallow clone at fe4a6074, go test -count=1 ./... in P2P-AI-Gateways/Go, hidden window.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Five packages pass; internal/gateway has 1 failing test. The git_commit tests (patch applied with real git am, 150 random diffs through git apply, local mode reports) pass on Windows.

passed not counted, failed 1, skipped not counted.

## Failures and analysis

TestWorkspaceToolsNodeCapabilities: a read-only node (no write tools) listed git_commit as available. Fixed in 53c84b43: git_commit also needs the node's write_file, because a copy that cannot change never has anything to commit.

## Verdict: fail

No reason recorded.

## How to reproduce

run D:\p2p-ai-ci\run-gc2.cmd on the PC

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gc2-summary.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_041124Z_gateway_fe4a607`
