# 2026-11-23_040404Z_gateway_760fed0 — PC full Go gateway suite: git_commit patch, replicas phase 1, rerun_failures, format_check (6 failures)

- **Date (UTC) / duration:** 2026-11-23T04:04:04Z / not recorded
- **Requested by / task or thread:** roadmap rank 5/6 thread
- **Commit / branch / PR:** 760fed01 / claude/project-thread-2jylpu (PR 626)
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

First run on Pheonix's Windows PC (rule: tests on the PC only) of the whole Go gateway module for the branch with rerun_failures, format_check, replicas phase 1 and git_commit checkpoint plus patch.

## How it was run

D:\p2p-ai-ci\run-gc1.cmd: shallow clone of the branch, go test -count=1 ./... in P2P-AI-Gateways/Go (no -race: no C compiler on the PC), hidden window.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All packages pass except internal/gateway: 6 tests fail.

passed 0, failed 6, skipped not counted.

## Failures and analysis

git_commit was listed as available where the copy's node cannot send changes back (revoked, restarted, below the trust level, no copy): 4 tests. The MCP write session list gained git_commit (expected list not updated). TestGitCommitPatch used a binary file the upload type allow-list refuses, so the delta collection failed. Fixed in fe4a6074 (git_commit needs the node's delta feature; test lists and the test file updated).

## Verdict: fail

No reason recorded.

## How to reproduce

run D:\p2p-ai-ci\run-gc1.cmd on the PC, or: cd P2P-AI-Gateways/Go && go test -count=1 ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gc1-summary.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_040404Z_gateway_760fed0`
