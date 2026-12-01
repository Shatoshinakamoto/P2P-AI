# 2026-12-01_014508Z_node-go-windows-fix_162a513 — Go node suite after the Windows key-mode test fix

- **Date (UTC) / duration:** 2026-12-01T01:45:08Z / 45.3 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 162a513b / PR 643
- **Area / components under test:** node-go-windows-fix (unit test)
- **Machine:** cloud container

## What was tested and why

Fix for PC local-ci test-all failure on 11562a9b (TestPeerIDIsStableAndKeyOwnerOnly on Windows)

## How it was run

go test ./... in P2P-AI-Nodes/Go on Linux, plus GOOS=windows go vet ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 0 (packages); exit code 0; duration 45.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `162a513b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_014508Z_node-go-windows-fix_162a513`
