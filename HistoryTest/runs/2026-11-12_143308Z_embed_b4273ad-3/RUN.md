# 2026-11-12_143308Z_embed_b4273ad-3 — embed_e2e.py node typescript (PC)

- **Date (UTC) / duration:** 2026-11-12T14:33:08Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** b4273ad / not recorded
- **Area / components under test:** embed (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Embedding endpoint end-to-end for the typescript node on Windows.

## How it was run

python scripts\embed_e2e.py --node typescript (cpp via cmake/Ninja build, MSYS2 gcc).

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd21-b4273ad` on 2026-11-12T14:33:08Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

9/9 checks passed, rc=0.

passed 9, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

python scripts/embed_e2e.py --node typescript

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd21-embed-typescript.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_143308Z_embed_b4273ad-3`
