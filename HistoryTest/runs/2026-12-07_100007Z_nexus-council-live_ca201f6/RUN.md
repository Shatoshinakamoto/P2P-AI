# 2026-12-07_100007Z_nexus-council-live_ca201f6 — E9c live councils: real gateway + real nexus-runtime (qwen2.5 0.5B q8_0)

- **Date (UTC) / duration:** 2026-12-07T10:00:07Z / 15.5 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ca201f6068a03e48424b92a7032e9b2b2a3daa71 (plus uncommitted changes) / claude/project-thread-hkmdqq (E9c)
- **Area / components under test:** nexus-council-live (integration test)
- **Machine:** cloud container

## What was tested and why

POST /v1/nexus/council on a gateway built from the working tree (E9b+E9c on main cf1debdc; binary sha256 prefix 1a4c313a3886f4f8) with GATEWAY_NEXUS_COUNCIL=on; one HTTP node = nexus-runtime serve (nexus-engine 8115f244, plain Ollama API on loopback) serving qwen-t (digest f31ca027). Four councils: majority, ballot, unanimous with a prompt-injection context, arbiter_veto. All seats use the same model on one node (only one model and node in the cloud).

## How it was run

python3 -I council_live.py (input folder); keys and node token read from files, not recorded

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 15.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ca201f6068a0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/council_live.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_100007Z_nexus-council-live_ca201f6`
