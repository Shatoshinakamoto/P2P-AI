# 2026-12-07_064132Z_local-ci_6fc0ac5 — PC local-ci test-all on PR 665 head 6fc0ac51 (fail: 2 Windows-only gateway tests from main)

- **Date (UTC) / duration:** 2026-12-07T06:41:32Z / 267.0 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 6fc0ac51 / PR 665
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/test-all.ps1 on Pheonix's Windows PC via local-ci

## How it was run

local-ci runner on push

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 1, skipped not counted; duration 267.0 s.

## Failures and analysis

Gateway Go: TestEngineShadowRoutesAsOffAndTracesCountsOnly and TestBoardsLocalEditsAndShapes check Unix 0600 mode bits (Windows reports 0666), and the shadow test leaves its trace file open so TempDir cleanup fails on Windows. Both tests came from main (2c542237 NR-14, cb67e5bd NR-11), not from this PR; main's own PC test-all is red the same way.

## Verdict: fail

PR 665 (ADR-039 M4) needs a PC pass before merge

## How to reproduce

python scripts\local_ci.py once --repo Shatoshinakamoto/P2P-AI --check test-all --sha 6fc0ac51f5d8f3ea374b7254daba9cfb8a927c9a --force

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pc_665_excerpt.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_064132Z_local-ci_6fc0ac5`
