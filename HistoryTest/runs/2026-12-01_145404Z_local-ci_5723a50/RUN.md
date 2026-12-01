# 2026-12-01_145404Z_local-ci_5723a50 — PC local-ci on PR 649 head 5723a50c

- **Date (UTC) / duration:** 2026-12-01T14:54:04Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 5723a50cc65443daf5c100a3c0b5c8f30adea59d / PR 649
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

local-ci test-all (+ desktop, volunteer-setup-ps1, scripts)

## How it was run

scripts/local_ci.py pass on Pheonix's PC

Only a written report of this run is available here: the raw logs are not in this folder.

Collected from `D:/p2p-ai-ci/local-ci/runs/2026-12-01_145404Z_Shatoshinakamoto__P2P-AI_5723a50cc654` on 2026-12-01T15:12:07Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

test-all FAIL at Node Go: TestJobLimitsHold sys_windows_test.go:493 process limit 4: the step started 5 children. Gateway Go passed (lockout fix worked).

passed 0, failed 1, skipped not counted.

## Failures and analysis

Flaky Windows job-limit probe; reproduced 1/10 on the same code (identical on main). Fixed in c3f9a12.

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `5723a50cc654` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_145404Z_local-ci_5723a50`
