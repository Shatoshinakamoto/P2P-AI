# 2026-11-12_083442Z_decentralized-interop_a99cabb — Original nodes (all five languages) attach to the decentralized gateway

- **Date (UTC) / duration:** 2026-11-12T08:34:42Z / 6.1 s
- **Requested by / task or thread:** Decentralized-discovery-thread
- **Commit / branch / PR:** a99cabb163453c8789fe89ab1263f2c8761765d5 / claude/project-thread-placvl
- **Area / components under test:** decentralized-interop (integration test)
- **Machine:** cloud container

## What was tested and why

run.mjs check-nodes: for Python, Go, TypeScript, Rust and C++, the real original node from P2P-AI-Nodes attaches to the decentralized TS gateway over the signed node protocol and answers a chat through /api/chat

## How it was run

Nodes built in the cloud container from this commit (go build -o p2pnode, tsc, cargo build, C++ cmake scratch build copied to P2P-AI-Nodes/CPP/build/p2pnode); stub Ollama on 127.0.0.1; node decentralized/run.mjs check-nodes

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 6.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a99cabb16345` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_083442Z_decentralized-interop_a99cabb`
