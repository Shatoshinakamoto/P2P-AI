# 2026-11-17_201658Z_node-go_787ab81 — Windows PC round 4: AppContainer isolation, final

- **Date (UTC) / duration:** 2026-11-17T20:16:58Z / not recorded
- **Requested by / task or thread:** security to-do sweep: Windows toolkit isolation
- **Commit / branch / PR:** 787ab81 / claude/project-thread-1x3ij1 (test harness at 787ab819)
- **Area / components under test:** node-go (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Final Windows check of the AppContainer toolkit isolation, including the no-fallback-after-refusal fix and its new test.

## How it was run

In a fresh clone at 787ab81: go vet ./internal/node/; go test -count=1 -v of the four AppContainer/handshake tests; go test -count=1 -v -run ToolHost|Workspace ./internal/node/. Run through Remote Control in the background; outputs relayed as text, full files kept on the PC with their SHA-256 in the summary log.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

4/4 targeted tests pass; 27 PASS, 0 FAIL in ToolHost|Workspace; 11 of 11 toolkit starts network isolated; no EPERM and no fallback lines.

passed 27, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

On Windows with Node.js 22.13+ on PATH: cd P2P-AI-Nodes/Go; go test -count=1 -v -run 'TestStartContainedRawChild|TestToolHostAppContainerRequired|TestToolHostAutoRefusalNoFallback|TestToolHostHandshakeChecks' ./internal/node/

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/r4-b.log`: log of the run
- `logs/r4-c-summary.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_201658Z_node-go_787ab81`
