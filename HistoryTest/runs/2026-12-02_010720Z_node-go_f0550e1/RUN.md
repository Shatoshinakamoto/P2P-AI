# 2026-12-02_010720Z_node-go_f0550e1 — Go node: join-file check, upstreams_file, full module tests (ADR-039 M1c)

- **Date (UTC) / duration:** 2026-12-02T01:07:20Z / 63.0 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** f0550e1bd165dc3a70579fc4826c9e3be77cb503 / M1c (branch claude/project-thread-b9erpn)
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

ParseJoinFile/JoinCheckLines (valid and 27 refused files, no value in errors), upstreams_file (strict parse, path resolution, setup.sh shape), and every Go node package for regressions

## How it was run

go vet ./... && go test -race -count=1 ./... in P2P-AI-Nodes/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 7 (packages); exit code 0; duration 63.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && go vet ./... && go test -race -count=1 ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_010720Z_node-go_f0550e1`
