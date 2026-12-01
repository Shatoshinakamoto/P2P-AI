# 2026-12-01_033146Z_p4-pc-local-ci_58206b7 — PC local-ci test-all on PR 644: Rust node failed to compile

- **Date (UTC) / duration:** 2026-12-01T03:31:46Z / not recorded
- **Requested by / task or thread:** ADR-037 P4 desktop config + gateway sandbox thread
- **Commit / branch / PR:** 58206b73 / 644
- **Area / components under test:** p4-pc-local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Scheduled local checks (test-all) on the PR 644 head.

## How it was run

local-ci task on the PC, test-all.ps1 step by step.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

test-all failed at Node Rust: the deprecated Rust node's FIELDS array was declared [&str; 20] but the P4 compat edit added tls_pin_sha256 as entry 21. The other 3 checks were still running when this was recorded.

passed not counted, failed 1, skipped not counted.

## Failures and analysis

Node Rust compile error E0308 in src/discovery.rs:437.

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `58206b73` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pc-fail-excerpt.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_033146Z_p4-pc-local-ci_58206b7`
