# 2026-11-12_122823Z_gateway-relay_444e64c — Gateway relay: Go node module, p2pegress --check, node entrypoint and setup.sh option checks

- **Date (UTC) / duration:** 2026-11-12T12:28:23Z / 58.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 444e64cc84a79784993b94c04a4c366d4cf70b13 / claude/project-thread-zbymsc
- **Area / components under test:** gateway-relay (unit test)
- **Machine:** cloud container

## What was tested and why

The new p2pegress mode gateway (internal/egress/relay.go: exact host:port targets, address checks right before connect, private ranges only with the switch, rate, connection and idle limits) and the Go node's gateway_proxy setting (config rules, CONNECT tunnel with certificate checks on, never the environment proxy), plus the option checks of the stack: which p2pegress settings start, which P2P_NODE_GATEWAY_PROXY values the node entrypoint refuses, and the new setup.sh remote-mode checks and .env lines.

## How it was run

projects/input/run_relay_unit.sh: Go 1.27.4; go vet for Linux and Windows; go test ./... -race -count=1 for the Go node module; govulncheck; then p2pegress --check as UID 65534 with 12 settings, the node entrypoint with 6 values, setup.sh --no-start in a throwaway copy of deploy/volunteer with 10 cases.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 6 (packages); exit code 0; duration 58.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `444e64cc84a7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/prebuild_cloud.sh`: test project as it was given to the test
- `projects/input/run_relay_unit.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_122823Z_gateway-relay_444e64c`
