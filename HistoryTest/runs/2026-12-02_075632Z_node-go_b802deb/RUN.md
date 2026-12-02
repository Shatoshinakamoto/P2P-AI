# 2026-12-02_075632Z_node-go_b802deb — Go node: fixed upstreams_file and reselect tests, full module

- **Date (UTC) / duration:** 2026-12-02T07:56:32Z / 64.6 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** b802debd3d41cbf2fae9b1f98078ef6b2a8494e4 / PR 656
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

TestUpstreamsFileFromSetup (Windows path expectation) and TestReselectAutoSwitchesOnlyWhenWorthIt (wider latency gap) after the PR 656 PC failure; the reselect test was also run 10 times with -race under an 8-process CPU load (all pass) before this record; then the whole Go module

## How it was run

go vet (linux and GOOS=windows) and go test -race ./... in P2P-AI-Nodes/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 7 (packages); exit code 0; duration 64.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && GOOS=windows go vet ./internal/node && go vet ./... && go test -race -count=1 ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_075632Z_node-go_b802deb`
