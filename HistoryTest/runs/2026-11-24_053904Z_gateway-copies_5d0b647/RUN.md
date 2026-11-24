# 2026-11-24_053904Z_gateway-copies_5d0b647 — PC local-ci test-all on the U1b head (one copy per kind)

- **Date (UTC) / duration:** 2026-11-24T05:39:04Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 5d0b647e / PR 636
- **Area / components under test:** gateway-copies (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/local_ci.py test-all on Pheonix's PC for PR 636 head 5d0b647e (ADR-035 U1b)

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\local-ci\runs\2026-11-24_053904Z_Shatoshinakamoto__P2P-AI_5d0b647e007d\test-all.log` on 2026-11-24T06:01:59Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All component tests passed; Go gateway internal/gateway ok in 240.9 s; exit 0. local-ci/test-all status success 06:00Z.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `5d0b647e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/test-all.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-24_053904Z_gateway-copies_5d0b647`
