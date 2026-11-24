# 2026-11-24_063904Z_gateway-drafts_1edafc5 — PC local-ci 4/4 on the U4a head (incl. C++ re-build)

- **Date (UTC) / duration:** 2026-11-24T06:39:04Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 1edafc55 / PR 636
- **Area / components under test:** gateway-drafts (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/local_ci.py on the PC for PR 636 head 1edafc55: test-all, desktop, volunteer-setup-ps1, scripts

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\local-ci\runs\2026-11-24_063904Z_Shatoshinakamoto__P2P-AI_1edafc55c509` on 2026-11-24T09:00:40Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

local-ci 4 of 4 checks passed (test-all 13m09s, desktop 3m25s). Go gateway incl. drafts_sync_test.go ok; Runtime C++ built and passed this time, so the 489eec14 compiler crash was a one-off.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `1edafc55` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/2026-11-24_063904Z_Shatoshinakamoto__P2P-AI_1edafc55c509/desktop.log`: log of the run
- `logs/2026-11-24_063904Z_Shatoshinakamoto__P2P-AI_1edafc55c509/scripts.log`: log of the run
- `logs/2026-11-24_063904Z_Shatoshinakamoto__P2P-AI_1edafc55c509/summary.json`: log of the run
- `logs/2026-11-24_063904Z_Shatoshinakamoto__P2P-AI_1edafc55c509/test-all.log`: log of the run
- `logs/2026-11-24_063904Z_Shatoshinakamoto__P2P-AI_1edafc55c509/volunteer-setup-ps1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-24_063904Z_gateway-drafts_1edafc5`
