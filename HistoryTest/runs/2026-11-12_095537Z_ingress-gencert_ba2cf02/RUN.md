# 2026-11-12_095537Z_ingress-gencert_ba2cf02 — ingress gencert: leaf Authority Key Identifier (unit tests)

- **Date (UTC) / duration:** 2026-11-12T09:55:37Z / 0.6 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** ba2cf023656651dff3f905671b0ad42788de8653 / claude/project-thread-zbymsc
- **Area / components under test:** ingress-gencert (unit test)
- **Machine:** cloud container

## What was tested and why

The ingress unit tests, including the new check that the server certificate's Authority Key Identifier equals the CA's Subject Key Identifier (RFC 5280 4.2.1.1).

## How it was run

go test of the four ingress files with GO111MODULE=off and Go 1.27.4, as deploy/Dockerfile.ingress does.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped 0 (tests); exit code 0; duration 0.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ba2cf0236566` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_095537Z_ingress-gencert_ba2cf02`
