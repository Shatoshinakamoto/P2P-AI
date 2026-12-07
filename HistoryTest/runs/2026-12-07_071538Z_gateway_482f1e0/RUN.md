# 2026-12-07_071538Z_gateway_482f1e0 — Go gateway full unit suite after gofmt (AUD-P2P-11) and routing_presets comment change

- **Date (UTC) / duration:** 2026-12-07T07:15:38Z / 177.2 s
- **Requested by / task or thread:** W6 security leftovers thread
- **Commit / branch / PR:** 482f1e079ab5d5211205a989054c8a8e142ca33c / claude/project-thread-2g6zsr
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go gateway suite (go vet + go test ./...) to show the gofmt-only changes and the comment change break nothing; includes admin_scopes_test (routing profiles propose/apply split).

## How it was run

Go 1.27.4 toolchain (GOTOOLCHAIN auto), go vet ./... then go test ./... -count=1 in P2P-AI-Gateways/Go, cloud Linux.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 177.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `482f1e079ab5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_071538Z_gateway_482f1e0`
