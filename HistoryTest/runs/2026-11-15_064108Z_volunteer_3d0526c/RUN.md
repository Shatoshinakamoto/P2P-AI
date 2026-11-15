# 2026-11-15_064108Z_volunteer_3d0526c — Volunteer setup picks the host Ollama first (stub docker/curl/nvidia-smi/ss)

- **Date (UTC) / duration:** 2026-11-15T06:41:08Z / 1.0 s
- **Requested by / task or thread:** Restructure around one volunteer Docker setup and desktop app
- **Commit / branch / PR:** 3d0526c28830b35a5cb7663901a88da743de9299 / claude/project-thread-ewve7w
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

Restructure step 1: deploy/volunteer/setup.sh --ollama auto|host|bundled. Checks that auto uses a reachable host Ollama with any GPU (Docker Desktop loopback, Linux bridge address), falls back to the bundled Ollama otherwise with the OLLAMA_HOST hint, ignores a non-private bridge address from the engine, keeps --host-ollama as an alias, refuses bad values, and warns about a missing model, an old version and an Ollama on all addresses.

## How it was run

python3 -I scripts/test_volunteer_ollama_pick.py: the real setup.sh in a temporary copy of deploy/volunteer, remote-gateway mode, --no-start --no-build --no-probe, with stub docker, curl, nvidia-smi and ss on PATH. No Docker daemon, no network, no GPU. One mutation (accept any bridge address) was checked by hand before the run and was caught by test_linux_public_bridge_answer_is_ignored.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 14, failed 0, skipped 0; exit code 0; duration 1.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/test_volunteer_ollama_pick.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_064108Z_volunteer_3d0526c`
