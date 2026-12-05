# 2026-12-04_010511Z_gateway-go_fea64e6 — Go gateway full suite after Pass 9 (64 KiB node event body floor)

- **Date (UTC) / duration:** 2026-12-04T01:05:11Z / 126.4 s
- **Requested by / task or thread:** Pass 9 ADR-053
- **Commit / branch / PR:** fea64e6acdd2efdde1770f879f914cf2ad52e0a1 (plus uncommitted changes) / 658
- **Area / components under test:** gateway-go (unit test)
- **Machine:** cloud container

## What was tested and why

Full Go gateway module incl. TestNodeEventBodyFloor (16 KiB token event accepted with GATEWAY_MAX_BODY_BYTES 2048; over the floor 413; unauthenticated 401).

## How it was run

go vet + go test -count=1 ./... with a -modfile mapping golang.org/x and go.uber.org to GitHub mirrors; writable /data.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 2 (packages); exit code 0; duration 126.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `fea64e6acdd2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-04_010511Z_gateway-go_fea64e6`
