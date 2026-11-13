# 2026-11-12_221441Z_test-matrix_7242993 — test_matrix real stack: Debian 12, Ubuntu 24.04, Alpine 3.22

- **Date (UTC) / duration:** 2026-11-12T22:14:41Z / 8.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 724299315c0dfb0793c39f0008a1fbd5efb9bcb4 / claude/project-thread-zbymsc
- **Area / components under test:** test-matrix (e2e test)
- **Machine:** cloud container

## What was tested and why

test_matrix with the real Go gateway, three real Go nodes and three hardened runner containers on three Linux distributions (TEST ONLY stand-in runner images; the release dev-core images cannot be built in the cloud container). Checks one entry per distribution on the version, a test that fails on Ubuntu only, no peer ids, and that after a write_file only the copy's environment is tested.

## How it was run

python3 -I scripts/test_matrix_stack_e2e.py with --image p2p-ai/test-standin-sandbox:debian12, :ubuntu2404 and :alpine322 (Dockerfiles in projects/input), --fail-on ubuntu (the default). Go 1.27.4, Docker 29, Node.js 22.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 8.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `724299315c0d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/Dockerfile.alpine`: test project as it was given to the test
- `projects/input/Dockerfile.debian`: test project as it was given to the test
- `projects/input/Dockerfile.ubuntu`: test project as it was given to the test
- `projects/input/README.txt`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_221441Z_test-matrix_7242993`
