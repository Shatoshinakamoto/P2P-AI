# 2026-11-12_124046Z_volunteer-compare_63c7b65 — Comparison with the gateway relay, images rebuilt first, harness that explains no_capacity

- **Date (UTC) / duration:** 2026-11-12T12:40:46Z / 165.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 63c7b653522fb3a1e1ff54b29d5b1b5d8cce8f01 / claude/project-thread-zbymsc
- **Area / components under test:** volunteer-compare (e2e test)
- **Machine:** cloud container

## What was tested and why

The full A, B, C comparison again on the final relay commit, built from an empty start the same way as the runs where layout A's chats were refused (113228Z, 122953Z). Checks B behind the gateway relay again (every node network isolated, the relay refuses all but the gateway) and, if A's refusals come back, records the gateway scheduler's explanation and every container's log.

## How it was run

projects/input/prebuild_cloud.sh (the proxy CA as a BuildKit secret, never in a layer), then scripts/volunteer_compare.sh --replace --seq 20 --duration 20. Mock Ollama. A and B share one deploy/gateway on the default bridge address (B with --gateway-on-lan); C uses its own gateway on 127.0.0.1.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 165.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `63c7b653522f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/prebuild_cloud.sh`: test project as it was given to the test
- `projects/input/run_relay_unit.sh`: test project as it was given to the test
- `results/cmp4_out/A.json`: result file
- `results/cmp4_out/B.json`: result file
- `results/cmp4_out/C.json`: result file
- `results/cmp4_out/compare.md`: result file
- `results/cmp4_out/isolation.json`: result file
- `results/cmp4_out/logs/A1-ollama.log`: result file
- `results/cmp4_out/logs/A1-p2p-node.log`: result file
- `results/cmp4_out/logs/A1-sandbox.log`: result file
- `results/cmp4_out/logs/B2-gateway-relay.log`: result file
- `results/cmp4_out/logs/B2-ollama-mock.log`: result file
- `results/cmp4_out/logs/B2-p2p-node.log`: result file
- `results/cmp4_out/logs/B2-sandbox.log`: result file
- `results/cmp4_out/logs/C3-gateway.log`: result file
- `results/cmp4_out/logs/C3-ollama-mock.log`: result file
- `results/cmp4_out/logs/C3-p2p-node.log`: result file
- `results/cmp4_out/logs/C3-sandbox.log`: result file
- `results/cmp4_out/logs/shared-gateway-gateway.log`: result file
- `results/cmp4_out/relay.json`: result file
- `results/cmp4_out/resources.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 7 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_124046Z_volunteer-compare_63c7b65`
