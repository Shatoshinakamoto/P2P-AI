# 2026-12-02_013904Z_local-ci_9f2d0ee — PR 654 PC local-ci: 3 of 4 (gcc internal compiler error in untouched zstd C code)

- **Date (UTC) / duration:** 2026-12-02T01:39:04Z / 1023.0 s
- **Requested by / task or thread:** local-ci (owner's Windows PC)
- **Commit / branch / PR:** 9f2d0eeafbc21c560fcd04d7c1cc99e35dccef58 / PR 654
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

PR 654 (ADR-039 M1b) on the owner's Windows PC: test-all, desktop, volunteer-setup-ps1, scripts

## How it was run

local-ci poller pass 2026-12-02_013904Z

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 1, skipped not counted; duration 1023.0 s.

## Failures and analysis

test-all: MinGW gcc segfaulted (internal compiler error) compiling the vendored zstd divsufsort.c for P2P-AI-Distributed/CPP, which this PR does not touch; Go suites 129/0 passed in the same run

## Verdict: fail

No reason recorded.

## How to reproduce

python scripts\local_ci.py once --repo Shatoshinakamoto/P2P-AI --sha 9f2d0eeafbc21c560fcd04d7c1cc99e35dccef58 --force (D:\p2p-ai-ci\local-ci\runner)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/test-all-excerpt-1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary-1.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_013904Z_local-ci_9f2d0ee`
