# 2026-12-04_010415Z_node-go_fea64e6 — Go node full suite after Pass 9 (A1 per-job sender, A9 cancel reaches prefill)

- **Date (UTC) / duration:** 2026-12-04T01:04:15Z / 55.8 s
- **Requested by / task or thread:** Pass 9 ADR-053
- **Commit / branch / PR:** fea64e6acdd2efdde1770f879f914cf2ad52e0a1 / 658
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Full Go node suite incl. executor_stream_test.go (A1 rate at 100 ms RTT 165 vs 78 tok/s, first token alone, bounded batches incl. encoded size, local gateway batching, cancel stops events, cancel during a 30 s prefill) and the updated shutdown test.

## How it was run

go vet + go test -count=1 ./... with a -modfile that maps golang.org/x and go.uber.org modules to their GitHub mirrors (sandbox network limits); module code unchanged.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 7 (packages); exit code 0; duration 55.8 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-04_010415Z_node-go_fea64e6`
