# 2026-12-01_044534Z_p4-pc-local-ci_217e48f — PC local-ci on PR 644 head: 4 of 4 (test-all after a clean re-run)

- **Date (UTC) / duration:** 2026-12-01T04:45:34Z / not recorded
- **Requested by / task or thread:** ADR-037 P4 desktop config + gateway sandbox thread
- **Commit / branch / PR:** 217e48f2 / 644
- **Area / components under test:** p4-pc-local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Scheduled local checks on the final PR 644 head (Rust node fix).

## How it was run

local-ci task on the PC: desktop, scripts and volunteer-setup-ps1 from the 03:39Z pass; test-all re-run with local_ci.py once --check test-all --sha --force from the runner dir with PATH reset to the Machine+User registry PATH, after deleting the poisoned P2P-AI-Distributed/CPP/build-ci.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

desktop 8 steps pass (3m34s); scripts pass; volunteer-setup-ps1 pass; test-all pass (16m27s): every component suite incl. Go gateway/node, Node Rust, Node C++, Runtime C++ and Web. The 03:39Z scheduled test-all failed only on a transient libsodium download from GitHub release assets (HTTP 618).

passed 4, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `217e48f2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pc-644-statuses.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_044534Z_p4-pc-local-ci_217e48f`
