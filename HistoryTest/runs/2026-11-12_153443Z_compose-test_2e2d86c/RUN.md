# 2026-11-12_153443Z_compose-test_2e2d86c — Go gateway suite with the compose-test toolkit

- **Date (UTC) / duration:** 2026-11-12T15:34:43Z / 139.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 2e2d86c1b7e7caf0bff8165a474ce294050b6e7e (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** compose-test (unit test)
- **Machine:** cloud container

## What was tested and why

go vet and the whole Go gateway suite with the race detector, with the new compose_up_test tool: the compose capability record (a broker with a network or no usable engine is not used), the GATEWAY_COMPOSE_TESTS setting (off by default, needs node listener, workspace tools and EXEC), deny by default on the route, in runs, in /v1/toolkits and in MCP, the signed command holds only the sanitized document, the time limit lowered to the node's, hostile and failing node answers bounded and in the gateway's own words, one test per node, trust levels (also with the broker on a second node), every call in an agent run waits for the owner and Auto-approve never approves it, the registry manifest matches the table, the example call fits its schema.

## How it was run

go vet ./... and go test -race -count=1 ./... in P2P-AI-Gateways/Go, Go 1.27.4.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 139.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2e2d86c1b7e7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_153443Z_compose-test_2e2d86c`
