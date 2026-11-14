# 2026-11-14_122626Z_selftrain_9cfee57 — selftrain_e2e real-model mode: allow-list refusals and load/unload, Go and Python nodes

- **Date (UTC) / duration:** 2026-11-14T12:26:26Z / 144.7 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 9cfee573e105ff28f2e778f79577e801d928e962 / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** cloud container

## What was tested and why

The new --ollama-url/--model mode of scripts/selftrain_e2e.py, before it is used on the PC with a real model. Nine refusal cases (https, non-loopback host, no port, path, user, bad model name, --model alone, model not installed, another model loaded) must exit 2; then a full run with the Go and the Python node against an Ollama stand-in where the model starts unloaded, so the script must load it, the eval must score, and nothing may be left loaded afterwards.

## How it was run

The repo mock Ollama (deploy/mock_ollama.py) on a loopback port with two models stands in for a real Ollama; it implements /api/tags, /api/ps and keep_alive 0 unloads. Driver: real_mode_check.sh (attached as an artifact). No real model is used here; the real-model run is the PC batch.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 13, failed 0, skipped not counted; exit code 0; duration 144.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9cfee573e105` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/real_mode_check.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_122626Z_selftrain_9cfee57`
