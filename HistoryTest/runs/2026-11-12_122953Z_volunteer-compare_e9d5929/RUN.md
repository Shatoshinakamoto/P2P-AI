# 2026-11-12_122953Z_volunteer-compare_e9d5929 — Comparison runs with the gateway relay: B's node reaches its gateway only through the relay

- **Date (UTC) / duration:** 2026-11-12T12:29:53Z / 235.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** e9d59296ebfc1f0359d1b213b81ce6b8d3f6e4f4 / claude/project-thread-zbymsc
- **Area / components under test:** volunteer-compare (e2e test)
- **Machine:** cloud container

## What was tested and why

Layouts A (peer-node + gateway), B (all-in-one node in remote mode) and C (all-in-one stack, own gateway), after the gateway relay: in B the node is on internal networks only and its gateway connection is a CONNECT tunnel through gateway-relay, the one container on gateway_egress. Checks that B still attaches and measures like before, that every network the B node joins is isolated (before: gateway_egress NOT_ISOLATED), that the relay opens a tunnel to the gateway address and refuses the host's other ports, a public site, cloud metadata and an unlisted name, and that A and C are unchanged.

## How it was run

Images built from this commit by projects/input/prebuild_cloud.sh (the proxy CA as a BuildKit secret, never in a layer), then scripts/volunteer_compare.sh --replace --seq 20 --duration 20: 20 sequential chats after three warm-ups, 8 client threads with one key each for 20 s, 5 code jobs, then the isolation probe on every node network and, for B, the relay probe. A and B share one separate deploy/gateway on the default bridge address with approval on (B passes --gateway-on-lan for it); C uses its own gateway on 127.0.0.1. Mock Ollama.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 235.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `e9d59296ebfc` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/prebuild_cloud.sh`: test project as it was given to the test
- `projects/input/run_relay_unit.sh`: test project as it was given to the test
- `results/cmp_relay_out/A.json`: result file
- `results/cmp_relay_out/B.json`: result file
- `results/cmp_relay_out/C.json`: result file
- `results/cmp_relay_out/compare.md`: result file
- `results/cmp_relay_out/isolation.json`: result file
- `results/cmp_relay_out/relay.json`: result file
- `results/cmp_relay_out/resources.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 4 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_122953Z_volunteer-compare_e9d5929`
