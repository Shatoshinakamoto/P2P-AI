# 2026-11-17_071021Z_node-go_b9edb73 — Go node: activity list (G1) and full suite (re-run)

- **Date (UTC) / duration:** 2026-11-17T07:10:21Z / 31.1 s
- **Requested by / task or thread:** desktop admin port thread, R3 G1
- **Commit / branch / PR:** b9edb7333f78f05fb25cddbf37dde7a10ce06e1f / claude/project-thread-1y6zcp
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

The new activity ring and GET /activity on the Go node's loopback status server (NODE-SPEC 9.1): metadata only, cleaned strings, bounded ring and waiting set, newest first, forwarded commands, unverified envelopes, POST refused. Plus gofmt of the changed files, go vet and every Go package test.

## How it was run

cd P2P-AI-Nodes/Go; gofmt -l on the three changed files must print nothing; go vet ./...; go test -count=1 ./...; then the Activity tests verbose. The earlier run 2026-11-17_071002Z failed on an unrelated unformatted file already on main.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 0 (tests); exit code 0; duration 31.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b9edb7333f78` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/activity.go`: test project as it was given to the test
- `projects/input/activity_test.go`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_071021Z_node-go_b9edb73`
