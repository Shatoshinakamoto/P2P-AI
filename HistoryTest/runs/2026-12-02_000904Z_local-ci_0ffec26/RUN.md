# 2026-12-02_000904Z_local-ci_0ffec26 — PC local-ci PR 653 (M1a): 3/4, test-all hit go vet toolchain panic

- **Date (UTC) / duration:** 2026-12-02T00:09:04Z / 316.0 s
- **Requested by / task or thread:** Plan multi-gateway nodes and orchestrators / M1a
- **Commit / branch / PR:** 0ffec26dd46878f848bafc41015e97714dfe222c / 653
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Windows PC local checks for PR 653

## How it was run

Scheduled local-ci pass

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 1, skipped not counted; duration 316.0 s.

## Failures and analysis

test-all: go vet (Go 1.27.4) panicked inside its printf analyzer on the gateway package, which PR 653 does not change; go vet on the same commit exited 0 by hand right after. Toolchain crash, not a code finding.

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `0ffec26dd468` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/test-all-excerpt.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_000904Z_local-ci_0ffec26`
