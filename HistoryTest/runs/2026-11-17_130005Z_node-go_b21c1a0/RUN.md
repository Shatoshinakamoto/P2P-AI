# 2026-11-17_130005Z_node-go_b21c1a0 — Go node file history (GET /changes): new tests and every Go package

- **Date (UTC) / duration:** 2026-11-17T13:00:05Z / 33.1 s
- **Requested by / task or thread:** desktop admin port thread: node file history (G2)
- **Commit / branch / PR:** b21c1a03a37b895a38b9c68040d0128ca9a66921 / claude/project-thread-1y6zcp
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

The Go node's file history of project copies (gap G2, NODE-SPEC 9.2): line counts, what each write tool records, the history file's bounds, link refusal and owner-only mode, removal with the copy (drop, prune), the synced entry after materialize, and the loopback /changes route end to end through the real fs-workspace toolkit (contents never served). Plus every other Go package, so nothing regressed.

## How it was run

bash g2-tests.sh: gofmt on the changed files, go vet ./..., the new tests verbose, then go test ./... (Node.js 22 for the toolkit).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 0 (tests); exit code 0; duration 33.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

From the repository root: bash projects/input/g2-tests.sh.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/g2-tests.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_130005Z_node-go_b21c1a0`
