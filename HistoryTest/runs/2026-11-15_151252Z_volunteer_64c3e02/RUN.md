# 2026-11-15_151252Z_volunteer_64c3e02 — Hardware profile on the PC: auto picks gpu-large, gpu-small start gives 16384 context on the host Ollama

- **Date (UTC) / duration:** 2026-11-15T15:12:52Z / 63.0 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 64c3e02a / PR #493
- **Area / components under test:** volunteer (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

setup.sh --hardware on a real machine: auto detection of GPU memory on Windows (AMD, registry query) and total memory; a real start with the host Ollama and a profile, checking that ollama-guard's GUARD_NUM_CTX makes the host Ollama load the model with the profile's context, and that the chat works.

## How it was run

Source: git archive of 64c3e02a. (1) bash setup.sh --no-start (auto); (2) bash setup.sh --force --hardware gpu-small, volunteer_stack_check.py --model qwen2.5-coder:7b, /api/ps on the host Ollama; (3) docker compose down, then unload qwen2.5-coder:7b because it was not loaded before the run. --apply-ollama-settings was NOT run (it changes the volunteer's own Ollama; waiting for Pheonix). Script rs2-hw.sh in artifacts.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

(1) auto picked gpu-large from 20 GB of GPU memory (RX 7900 XT; the registry query works where AdapterRAM stops at 4 GB), 96 GB memory; models qwen2.5-coder:7b,embeddinggemma, context 16384, context pool on; it warned that the host Ollama has no embeddinggemma. (2) gpu-small: setup exit 0, probes isolated, GUARD_NUM_CTX=16384 in the guard, stack check 4 of 4 (chat 2457 ms), and the host Ollama reported qwen2.5-coder:7b loaded with context_length 16384. (3) down exit 0, model unloaded (200), bench-ollama-models untouched.

passed 4, failed 0, skipped not counted; duration 63.0 s.

## Failures and analysis

None. Not covered here: gpu-large's embedding model (embeddinggemma is not on this PC's Ollama, and pulling it changes the volunteer's Ollama) and --apply-ollama-settings.

## Verdict: pass

No reason recorded.

## How to reproduce

On the PC: bash rs2-hw.sh (artifacts) next to the source archive of 64c3e02a

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/rs2-hw.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rs2-hw.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_151252Z_volunteer_64c3e02`
