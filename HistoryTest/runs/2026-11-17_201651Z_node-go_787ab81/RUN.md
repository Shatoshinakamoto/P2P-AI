# 2026-11-17_201651Z_node-go_787ab81 — Go node internal/node on Linux plus Windows vet, after the AppContainer launcher

- **Date (UTC) / duration:** 2026-11-17T20:16:51Z / 34.4 s
- **Requested by / task or thread:** security to-do sweep: Windows toolkit isolation
- **Commit / branch / PR:** 787ab819ad596ea7e4daa901e62d3db2e5260337 / claude/project-thread-1x3ij1
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

The Windows AppContainer launcher for the workspace toolkit changes the shared toolkit start code (toolhost.go). This run checks that Linux behaviour (network namespace, supervision, handshake checks) is unchanged and that the Windows build vets cleanly.

## How it was run

gofmt check, go vet for linux and windows, then go test -count=1 ./internal/node/ on Linux with Node.js from PATH.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 34.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `787ab819ad59` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_201651Z_node-go_787ab81`
