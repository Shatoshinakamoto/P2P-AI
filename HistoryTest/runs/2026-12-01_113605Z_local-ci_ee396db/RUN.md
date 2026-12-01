# 2026-12-01_113605Z_local-ci_ee396db — PC local-ci on PR 649 head ee396db5

- **Date (UTC) / duration:** 2026-12-01T11:36:05Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ee396db51188f25efd2cc39a0d38d7308b95d793 / PR 649
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

local-ci test-all, desktop, volunteer-setup-ps1, scripts

## How it was run

scripts/local_ci.py pass on Pheonix's PC (Windows)

Only a written report of this run is available here: the raw logs are not in this folder.

Collected from `D:/p2p-ai-ci/local-ci/runs/2026-12-01_113605Z_Shatoshinakamoto__P2P-AI_ee396db51188` on 2026-12-01T14:47:56Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

desktop pass (8 steps, 4m44s); volunteer-setup-ps1 pass; scripts pass; test-all FAIL at Gateway Go: TestWorkspaceSyncNodeRestart node_workspace_test.go:446 sync got 429 want 202 locked_out

passed 3, failed 1, skipped not counted.

## Failures and analysis

TestWorkspaceSyncNodeRestart: old fake node kept heartbeating with a superseded token after the simulated restart; 29 failed auths from 127.0.0.1 vs limit 10/min tripped the lockout on the loaded PC. Fixed in 9916eb10 (test-only).

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `ee396db51188` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_113605Z_local-ci_ee396db`
