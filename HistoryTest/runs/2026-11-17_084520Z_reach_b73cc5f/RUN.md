# 2026-11-17_084520Z_reach_b73cc5f — Phase 4 router mapping: Go unit tests with the race detector, vet, gofmt and govulncheck (Nodes Go module), rerun with p

- **Date (UTC) / duration:** 2026-11-17T08:45:20Z / 40.7 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** b73cc5f149664f800b01668b0f5d6b13f921a7be (plus uncommitted changes) / claude/project-thread-vldxj2
- **Area / components under test:** reach (unit test)
- **Machine:** cloud container

## What was tested and why

internal/reach (portmap_test.go: fake PCP and NAT-PMP router; all earlier reach tests), cmd/p2preach (--portmap argument cases) and the rest of the P2P-AI-Nodes/Go module; gofmt, go vet, govulncheck. Replaces the invalidated 2026-11-17_084404Z_reach_b73cc5f.

## How it was run

Cloud container, go1.27.4, P2P_REACH_TEST_ALLOW_ROOT=1 (the container runs as root), set -o pipefail, govulncheck from ~/go/bin.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 1, skipped 0 (tests); exit code 1; duration 40.7 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

cd P2P-AI-Nodes/Go && go test -race ./... && go vet ./... && test -z "$(gofmt -l .)" && govulncheck ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084520Z_reach_b73cc5f`
