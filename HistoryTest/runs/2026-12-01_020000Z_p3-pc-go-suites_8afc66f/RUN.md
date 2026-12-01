# 2026-12-01_020000Z_p3-pc-go-suites_8afc66f — Go node and gateway suites on the PC (Windows) at 8afc66f6

- **Date (UTC) / duration:** 2026-12-01T02:00:00Z / not recorded
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 8afc66f6 / PR 643
- **Area / components under test:** p3-pc-go-suites (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Direct run before the scheduled local checks, to catch more Windows-only failures

## How it was run

Shallow clone at 8afc66f6 on the PC; go test ./... -count=1 in P2P-AI-Nodes/Go and P2P-AI-Gateways/Go (Go 1.27.3, Windows)

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Gateway: all 6 packages ok (internal/gateway 171.6 s, incl. the P3b tests). Node: all packages ok except internal/reach TestPunchTCPPathWhenUDPBlocked ('no TCP path') in the full run; re-run alone 3 times with -count=3: 3/3 pass in 0.26 s each.

passed 17, failed 1, skipped not counted.

## Failures and analysis

internal/reach is not changed by PR 643 and passed in the PC check of ee7b6ca0; the failure looks timing-dependent under full-suite load (flaky). Left as is; watch it in the scheduled pass.

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `8afc66f6` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_020000Z_p3-pc-go-suites_8afc66f`
