# 2026-11-12_134949Z_web-browse-gateway_9a5a314 — web_browse gateway tool: gateway module tests, node and runner tests, helpers

- **Date (UTC) / duration:** 2026-11-12T13:49:49Z / 134.9 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 9a5a3145864fd231113494fc59efcf5c90a1c930 / claude/project-thread-zbymsc
- **Area / components under test:** web-browse-gateway (unit test)
- **Machine:** cloud container

## What was tested and why

The gateway half of web_browse (net_browse.go: browser record, step grammar, typed-text approval, result view; net_tools.go shared node command), the whole gateway module, the node's web client and the web runner packages, and the remote_gateway_e2e.py helper tests.

## How it was run

bash run_gw_unit.sh from the repository root (gofmt, go vet, go test -count=1 ./... for the gateway module, the named web tests verbose, the node module's web packages, python3 -m unittest scripts/test_remote_gateway_e2e.py). Go 1.27.4.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0 (tests); exit code 0; duration 134.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9a5a3145864f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/run_gw_unit.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_134949Z_web-browse-gateway_9a5a314`
