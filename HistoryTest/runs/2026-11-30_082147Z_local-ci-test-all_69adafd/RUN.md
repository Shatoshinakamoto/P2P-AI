# 2026-11-30_082147Z_local-ci-test-all_69adafd — PC rerun of the two real-tool tests that failed in local-ci

- **Date (UTC) / duration:** 2026-11-30T08:21:47Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 69adafdd / PR 637
- **Area / components under test:** local-ci-test-all (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

TestDocsProgramsWithRealTools and TestDiagnosticsScriptWithRealTools, which failed under load in the local-ci run before this one.

## How it was run

go test -count=1 -v -run 'TestDocsProgramsWithRealTools|TestDiagnosticsScriptWithRealTools' ./internal/gateway in P2P-AI-Gateways/Go of the local-ci worktree (HEAD 69adafdd).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Both passed: 3.91 s and 2.51 s; package ok in 6.6 s.

passed 2, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

Check whether the failures were the PR's or load.

## How to reproduce

Check out commit `69adafdd` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rerun-637-realtools.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_082147Z_local-ci-test-all_69adafd`
