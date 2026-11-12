# 2026-11-12_105803Z_volunteer-compare_b1c09bc — Comparison runs: today's peer-node layout (A), all-in-one node with a separate gateway (B), all-in-one stack (C)

- **Date (UTC) / duration:** 2026-11-12T10:58:03Z / 592.9 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** b1c09bc646b1f2b8c00b7913c808bbd692fda218 / claude/project-thread-zbymsc
- **Area / components under test:** volunteer-compare (e2e test)
- **Machine:** cloud container

## What was tested and why

Measures the three volunteer layouts with the same code (scripts/volunteer_compare.py): setup time, attach and model readiness, sequential and concurrent chat latency, code jobs, containers, memory, published ports, and an isolation probe on every network the node joins. Mock Ollama, so the times are the gateway, node, TLS and scheduling plumbing.

## How it was run

Images built from this commit by projects/input/prebuild_cloud.sh (the proxy CA as a BuildKit secret, never in a layer), then scripts/volunteer_compare.sh --replace --seq 20 --duration 20: 20 sequential chats after three warm-ups, 8 client threads with one key each for 20 s, 5 code jobs. A and B share one separate deploy/gateway on the default bridge address with approval on; C uses its own gateway on 127.0.0.1.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 592.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b1c09bc646b1` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/prebuild_cloud.sh`: test project as it was given to the test
- `results/cmp_out/A.json`: result file
- `results/cmp_out/B.json`: result file
- `results/cmp_out/C.json`: result file
- `results/cmp_out/compare.md`: result file
- `results/cmp_out/isolation.json`: result file
- `results/cmp_out/resources.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_105803Z_volunteer-compare_b1c09bc`
