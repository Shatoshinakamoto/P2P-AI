# 2026-11-12_113228Z_volunteer-compare_47942a3 — Comparison runs after instant pickup and the answer check: A peer-node + gateway, B all-in-one node + gateway, C all-in-

- **Date (UTC) / duration:** 2026-11-12T11:32:28Z / 265.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 47942a36a0f57a8e588d2457b096ff3c6e4baa5f / claude/project-thread-zbymsc
- **Area / components under test:** volunteer-compare (e2e test)
- **Machine:** cloud container

## What was tested and why

Repeats run 2026-11-12_105803Z_volunteer-compare_b1c09bc after #382 (answer check, per-peer rate bucket) and instant pickup, with the same command, to measure job latency and the empty answers again.

## How it was run

Images built from this commit by projects/input/prebuild_cloud.sh (the proxy CA as a BuildKit secret, never in a layer), then scripts/volunteer_compare.sh --replace --seq 20 --duration 20: 20 sequential chats after three warm-ups, 8 client threads with one key each for 20 s, 5 code jobs. A and B share one separate deploy/gateway on the default bridge address with approval on; C uses its own gateway on 127.0.0.1. Mock Ollama.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 265.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `47942a36a0f5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/prebuild_cloud.sh`: test project as it was given to the test
- `projects/input/run_go_suites.sh`: test project as it was given to the test
- `results/cmp2_out/A.json`: result file
- `results/cmp2_out/B.json`: result file
- `results/cmp2_out/C.json`: result file
- `results/cmp2_out/compare.md`: result file
- `results/cmp2_out/isolation.json`: result file
- `results/cmp2_out/resources.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_113228Z_volunteer-compare_47942a3`
