# 2026-11-15_030425Z_selftrain_8eac299 — Idle-lost mode, cloud: Go, Python, Rust and TypeScript nodes; the time window closes mid-eval

- **Date (UTC) / duration:** 2026-11-15T03:04:25Z / not recorded
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 8eac299e / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** cloud container

## What was tested and why

New --expect-idle-lost window mode of scripts/selftrain_e2e.py: the mock answers each prompt after 40 s (MOCK_OLLAMA_HANG_S) and the node's only time window closes while the eval runs. Checks that the node stops the eval with idle_lost, the gateway counts it aborted and stores no score. Also: argument refusals, the default mode (no regression) and the mock drift check.

## How it was run

python3 scripts/selftrain_e2e.py --node go|python --expect-idle-lost window (in parallel); then --node typescript|rust|cpp --expect-idle-lost window in parallel; typescript again alone; --node go default mode; python3 -I scripts/test_mock_ollama.py; --expect-idle-lost user_input on Linux and --hang 5 (both must exit 2). Linux cloud container, 4 CPUs.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Go 13/13, Python 13/13, Rust 13/13 (each: eval sent, stopped after the window closed, aborted 1, completed 0, no score, 3 to 4 of 8 generations started, node log idle_lost, node held by outside_windows). TypeScript in parallel with the Rust and C++ builds: 12/13, the first status check read 'not idle, no reason' (status before the node's first idle reading; the idle-lost checks all passed); TypeScript alone: 13/13. C++: setup error, exit 2 (GitHub archive downloads answer 403 in the cloud; covered by the PC batch). Default mode Go 18/18; mock drift check 9/9; both refusals exit 2.

passed 89, failed 1, skipped not counted.

## Failures and analysis

TypeScript under load: settling check failed on the first status (empty reason list). Fixed in 774cbca7 by waiting for the node's first idle reading.

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `8eac299e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/args1.log`: log of the run
- `logs/cpp.log`: log of the run
- `logs/go-default.log`: log of the run
- `logs/go.log`: log of the run
- `logs/mock.log`: log of the run
- `logs/py.log`: log of the run
- `logs/rust.log`: log of the run
- `logs/typescript.log`: log of the run
- `logs/typescript2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_030425Z_selftrain_8eac299`
