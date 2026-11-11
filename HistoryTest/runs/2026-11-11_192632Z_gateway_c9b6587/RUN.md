# 2026-11-11_192632Z_gateway_c9b6587 — Go gateway: vet and every test with the race detector on Go 1.27.4

- **Date (UTC) / duration:** 2026-11-11T19:26:32Z / 164.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** c9b658786c05c20f0592bab1f0a68f801ba1ee0d / claude/project-thread-zbymsc
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

The gateway module compiled and tested with the Go version of the new pinned build image (1.27.4), to show the patch release changes no behaviour the tests cover. The module's go.mod names go 1.26.0 as its minimum; the images build it with the pinned toolchain.

## How it was run

GOTOOLCHAIN=go1.27.4; go version, go vet ./..., go test ./... -race -count=1 in P2P-AI-Gateways/Go. Linux, cloud container.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 164.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && GOTOOLCHAIN=go1.27.4 sh -c 'go version && go vet ./... && go test ./... -race -count=1'

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_192632Z_gateway_c9b6587`
