# 2026-12-04_002149Z_node-go_87674d6 — Go node full suite after Pass 8 (NEXUS limits, ledger, freshness)

- **Date (UTC) / duration:** 2026-12-04T00:21:49Z / 60.4 s
- **Requested by / task or thread:** Pass 8 ADR-052
- **Commit / branch / PR:** 87674d65529e38a8a1db6ff2c54bced16329935f (plus uncommitted changes) / 658
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Full Go node suite incl. nexus_compat_test.go (14 tests: C1 limits, busy handshake, C2 ledger, G1 caps refresh, G3 501).

## How it was run

go vet + go test -count=1 ./... with a -modfile that maps golang.org/x and go.uber.org modules to their GitHub mirrors (sandbox network limits); module code unchanged.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 7 (packages); exit code 0; duration 60.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `87674d65529e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-04_002149Z_node-go_87674d6`
