# 2026-12-07_112621Z_nexus-swarm-live_ca138bc — E10 live: Go gateway + 2 Go nodes + 2 nexus-runtimes, swarm grants

- **Date (UTC) / duration:** 2026-12-07T11:26:21Z / 0.6 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ca138bc25fe020240cc863ee7092a9ff5abdd05b / claude/project-thread-hkmdqq
- **Area / components under test:** nexus-swarm-live (e2e test)
- **Machine:** cloud container

## What was tested and why

Real stack on loopback: gateway GATEWAY_NEXUS_SWARM=on (build of this commit), two Go nodes with nexus_swarm_grants, two nexus-runtime serve --profile p2p-ai (nexus-engine main ac9e75b7, release) sharing qwen2.5-0.5b-instruct-q8_0.gguf in one NEXUS swarm, gateway node key pinned as grant issuer in both swarm.json files. Checks that Go-signed grants are accepted by the real Rust verifier, and that tampered or unpinned grants are refused.

## How it was run

python3 -I swarm_live.py <stack folder> (input folder; probe.py was the first manual probe); keys and tokens read from owner-only files, not recorded

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.6 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: partial

The command ended with exit code 0.

## How to reproduce

Check out commit `ca138bc25fe0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gw.log`: log of the run
- `logs/node1.log`: log of the run
- `logs/node2.log`: log of the run
- `logs/output.log`: log of the run
- `logs/rt1.log`: log of the run
- `logs/rt2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/probe.py`: test project as it was given to the test
- `projects/input/swarm_live.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_112621Z_nexus-swarm-live_ca138bc`
