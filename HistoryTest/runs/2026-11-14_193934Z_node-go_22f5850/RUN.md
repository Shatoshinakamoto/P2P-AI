# 2026-11-14_193934Z_node-go_22f5850 — Cloud checks of the chaos-runs bundle rebased on main f332621

- **Date (UTC) / duration:** 2026-11-14T19:39:34Z / not recorded
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 22f5850c1e4153a097864c00ab5f4fa74deec27f / claude/project-thread-wray30
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Before the PR: the Go node suite (includes the new backend connect bound test) and the Compose mock drift check, after rebasing the PC chaos-runs commits on main f332621 (dropping the mock attributes that #481 already added).

## How it was run

cd P2P-AI-Nodes/Go && go test -count=1 ./... ; python3 -I scripts/test_mock_ollama.py

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Go node: every package ok. Mock drift check: 9 of 9.

passed 10, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `22f5850c1e41` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/go-node-test.log`: log of the run
- `logs/mock.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_193934Z_node-go_22f5850`
