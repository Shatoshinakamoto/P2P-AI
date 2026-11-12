# 2026-11-12_133429Z_remote-gateway_3ee98e6 — Remote-mode volunteer stack against a gateway on a host LAN address (cloud, Linux Docker)

- **Date (UTC) / duration:** 2026-11-12T13:34:29Z / 24.3 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 3ee98e6229016a363cd1faed0f461500115d0c8c / claude/project-thread-zbymsc
- **Area / components under test:** remote-gateway (e2e test)
- **Machine:** cloud container

## What was tested and why

scripts/remote_gateway_e2e.py: a throw-away native Go gateway (admin API on 127.0.0.1, node port on a private host address only, test CA, approval on); setup.sh refusals (private without --gateway-on-lan, loopback, plain http); setup.sh --gateway-on-lan --mock-ollama with probe-backend and probe-relay; attach, approval, chat; relay log line after the node's tunnel closes; the node comes back after a restart; CONNECT probe from relay_internal.

## How it was run

python3 scripts/remote_gateway_e2e.py --replace --lan-ip [REDACTED:private-ip] --no-build --out RESULTS. The cloud host has no RFC 1918 interface address (its outbound address is 192.0.2.x), so the Docker bridge address stands in for the LAN address; --no-build because the cloud's intercepting proxy breaks pip inside image builds (images from this session's earlier builds).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 24.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `3ee98e622901` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/rgw_out/gateway-relay.log`: result file
- `results/rgw_out/gateway.log`: result file
- `results/rgw_out/p2p-node.log`: result file
- `results/rgw_out/relay-probe.jsonl`: result file
- `results/rgw_out/relay.log`: result file
- `results/rgw_out/setup.log`: result file
- `results/rgw_out/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_133429Z_remote-gateway_3ee98e6`
