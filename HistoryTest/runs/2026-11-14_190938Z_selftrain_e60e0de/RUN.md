# 2026-11-14_190938Z_selftrain_e60e0de — PC batch st5 (Windows, no Docker): real model qwen2.5:3b, battery_unknown and real user input hold the node

- **Date (UTC) / duration:** 2026-11-14T19:09:38Z / not recorded
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** e60e0dea / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The self-training checks still open on Windows: (1) a real model answering the eval (qwen2.5:3b in the host Ollama, Go and Python nodes); (2) the TypeScript node with the default never_on_battery rule reports battery_unknown and never gets an eval; (3) real Windows input (SendInput zero-pixel mouse moves every 3 s, st5-input.ps1) holds the Go and Python nodes in user_input; (4) a control run with the mock, which also proves the mock Ollama fix (#481) on Windows. Supersedes 2026-11-14_190906Z_selftrain_e60e0de (logs missing there).

## How it was run

run-st5.cmd and st5-input.ps1 (in logs/) on the PC, bundle st5-e60e0dea.bundle (branch commit e60e0dea: main 0ca457d plus the mock fix and --expect-blocked; never pushed as such, its content went into #481 and the next PR). scripts/selftrain_e2e.py --keep per step; only the process logs of each work folder were copied, the folders (throw-away keys) deleted. Host Ollama at 127.0.0.1:11434, nothing loaded before; GPU RX 7900 XT.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Control (Go, mock): 17 passed, 1 skipped (Windows ACL). Mock drift check 9/9. TypeScript --expect-blocked battery_unknown: held by battery_unknown after the settling period, no eval sent (6 passed, 1 failed). Go and Python --expect-blocked user_input: held by user_input, no eval sent (6 passed, 1 failed each). Real model Go and Python: one score row each, 8 tasks graded, 4 of 8 passed, the Go node's eval took 790 ms on the GPU, model unloaded afterwards (/api/ps empty) (15 passed, 1 failed, 2 skipped each).

passed 65, failed 5, skipped 5.

## Failures and analysis

Every failed line is the same script check, 'not idle yet right after start (settling)': the nodes list the blocking rule (battery_unknown, user_input) instead of settling when another rule holds, and against the real Ollama the first status came after the 30 s wait (Go) or before the first idle check with no reason (Python). The script was too strict, not the nodes: fixed in selftrain_e2e.py (blocked mode accepts the rule under test, the first-status wait is up to the settling period, real mode accepts idle_ready false with no reason). Re-run queued as batch st5b.

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `e60e0dea` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/logs/run-st5.cmd`: log of the run
- `logs/logs/st5-clone.log`: log of the run
- `logs/logs/st5-done.txt`: log of the run
- `logs/logs/st5-e2e-blocked-battery-typescript-gateway.log`: log of the run
- `logs/logs/st5-e2e-blocked-battery-typescript-mock-ollama.log`: log of the run
- `logs/logs/st5-e2e-blocked-battery-typescript-node.log`: log of the run
- `logs/logs/st5-e2e-blocked-battery-typescript.log`: log of the run
- `logs/logs/st5-e2e-blocked-input-go-gateway.log`: log of the run
- `logs/logs/st5-e2e-blocked-input-go-mock-ollama.log`: log of the run
- `logs/logs/st5-e2e-blocked-input-go-node.log`: log of the run
- `logs/logs/st5-e2e-blocked-input-go.log`: log of the run
- `logs/logs/st5-e2e-blocked-input-python-gateway.log`: log of the run
- `logs/logs/st5-e2e-blocked-input-python-mock-ollama.log`: log of the run
- `logs/logs/st5-e2e-blocked-input-python-node.log`: log of the run
- `logs/logs/st5-e2e-blocked-input-python.log`: log of the run
- `logs/logs/st5-e2e-control-go-gateway.log`: log of the run
- `logs/logs/st5-e2e-control-go-mock-ollama.log`: log of the run
- `logs/logs/st5-e2e-control-go-node.log`: log of the run
- `logs/logs/st5-e2e-control-go.log`: log of the run
- `logs/logs/st5-e2e-real-go-gateway.log`: log of the run
- `logs/logs/st5-e2e-real-go-node.log`: log of the run
- `logs/logs/st5-e2e-real-go.log`: log of the run
- `logs/logs/st5-e2e-real-python-gateway.log`: log of the run
- `logs/logs/st5-e2e-real-python-node.log`: log of the run
- `logs/logs/st5-e2e-real-python.log`: log of the run
- `logs/logs/st5-env.log`: log of the run
- `logs/logs/st5-hash.txt`: log of the run
- `logs/logs/st5-input.ps1`: log of the run
- `logs/logs/st5-mock.log`: log of the run
- `logs/logs/st5-ollama-ps-after.txt`: log of the run
- `logs/logs/st5-sha.txt`: log of the run
- `logs/logs/st5-start.txt`: log of the run
- `logs/logs/st5-ts-ci.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 6 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_190938Z_selftrain_e60e0de`
