# 2026-11-12_140058Z_web-browse-gateway_7be8b95 — web_browse after merging main: gateway module, node web packages, helpers

- **Date (UTC) / duration:** 2026-11-12T14:00:58Z / 119.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 7be8b95ea446cd38ec3f0fe87724e18c5292e82c / claude/project-thread-zbymsc
- **Area / components under test:** web-browse-gateway (unit test)
- **Machine:** cloud container

## What was tested and why

The same checks as 2026-11-12_134949Z after merging origin/main (embed command on all five nodes, which also touched node_attach.go), so the PR head is tested.

## How it was run

bash run_gw_unit.sh from the repository root (gofmt, go vet, go test -count=1 ./... for the gateway module, the named web tests verbose, the node module's web packages, python3 -m unittest scripts/test_remote_gateway_e2e.py). Go 1.27.4.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0 (tests); exit code 0; duration 119.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `7be8b95ea446` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/run_gw_unit.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_140058Z_web-browse-gateway_7be8b95`
