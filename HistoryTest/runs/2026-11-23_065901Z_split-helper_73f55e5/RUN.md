# 2026-11-23_065901Z_split-helper_73f55e5 — Go unit tests: splitlocal and shard, plus Windows and macOS vet and build

- **Date (UTC) / duration:** 2026-11-23T06:59:01Z / not recorded
- **Requested by / task or thread:** split sessions S5 thread
- **Commit / branch / PR:** 73f55e5a / claude/project-thread-6ls8ie
- **Area / components under test:** split-helper (unit test)
- **Machine:** cloud container

## What was tested and why

GGUF reader, auto split, init permissions, strict state, CA name constraints, Prepare against a TLS test gateway, p2pshard --max-model-bytes.

## How it was run

go test -v ./internal/splitlocal/ ./internal/shard/ on Linux; GOOS=windows go vet and go build of p2psplit and p2pshard; GOOS=darwin go vet.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

24 passed, 0 failed; Windows vet and build OK; macOS vet OK.

passed 24, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

All passed.

## How to reproduce

cd P2P-AI-Nodes/Go && go test -v ./internal/splitlocal/ ./internal/shard/

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/go-split-shard.log`: log of the run
- `logs/go-windows-vet.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_065901Z_split-helper_73f55e5`
