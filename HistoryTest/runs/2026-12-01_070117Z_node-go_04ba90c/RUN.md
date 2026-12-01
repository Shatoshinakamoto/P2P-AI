# 2026-12-01_070117Z_node-go_04ba90c — E1a Go node suite incl. Nexus model engine

- **Date (UTC) / duration:** 2026-12-01T07:01:17Z / 42.8 s
- **Requested by / task or thread:** Nexus runtime thread, ADR-038 E1a
- **Commit / branch / PR:** 04ba90c1e89d2d7326a2bfeecf4474e66298d24a / claude/project-thread-o4myjw
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Full Go node test suite (go vet + go test ./...) with the new NEXUS Engine model engine tests (nexus_backend_test.go): handshake shapes, routing to Nexus, fallback to Ollama, forced mode, token never logged, config checks, capabilities.

## How it was run

cd P2P-AI-Nodes/Go && go vet ./... && go test ./... -count=1

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 7 (packages); exit code 0; duration 42.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && go vet ./... && go test ./... -count=1

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_070117Z_node-go_04ba90c`
