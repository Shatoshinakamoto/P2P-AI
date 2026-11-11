# 2026-11-11_142154Z_gateway_51bf421 — Go gateway: whole test suite with the write guard after merging main (vet, race detector)

- **Date (UTC) / duration:** 2026-11-11T14:21:54Z / 115.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 51bf421ba6dffc2bef4e01393ca81718248487d6 / claude/project-thread-zbymsc
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

The Go gateway as this change lands: the write guard for write_file in agent runs merged with main 74f5d7f (idle evaluation jobs, ADR-023 slice S2c, and the Autopilot smoke change). The merge touched config.go (both sides added a default), so the whole module is tested again on the merged code.

## How it was run

go vet ./... then go test ./... -race -count=1 in P2P-AI-Gateways/Go. Cloud container, Linux, local Go toolchain. python3 is installed, so TestPyQuickCheckAgainstPython ran in its default size (standard library, at most 1500 files, up to 800 broken copies).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 115.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go vet ./... && go test ./... -race -count=1

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_142154Z_gateway_51bf421`
