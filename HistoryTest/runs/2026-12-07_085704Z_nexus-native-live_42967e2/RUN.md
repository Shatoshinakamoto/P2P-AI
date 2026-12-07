# 2026-12-07_085704Z_nexus-native-live_42967e2 — NR-8 live: Go node native lane against a real nexus-runtime (qwen2.5 0.5B q8_0 .nexus)

- **Date (UTC) / duration:** 2026-12-07T08:57:04Z / 1.7 s
- **Requested by / task or thread:** W1 NEXUS runtime thread (NR-8)
- **Commit / branch / PR:** 42967e2faa1df6291b4fde00dc6b61a2b0b8f7e5 / claude/project-thread-hkmdqq
- **Area / components under test:** nexus-native-live (e2e test)
- **Machine:** cloud container

## What was tested and why

The node's native lane against a real nexus-runtime serve --profile p2p-ai: handshake (service nexus-runtime), no models served without a pass list, the container served as nexus/qwen-t once a pass list pins its digest and engine version, generate and chat streamed through the node's native path (prefix stripped, never Ollama), and nothing served when the list pins another digest.

## How it was run

nexus-engine main 8115f2441d117221f27d54b1801c79920a1c7d86 built --release (nexus-runtime, nexus-ollama). nexus-ollama compile qwen2.5-0.5b-instruct-q8_0.gguf -o models/qwen-t.nexus --policy q8_0. nexus-runtime serve --models-dir models --port 11436 --profile p2p-ai --p2p-token-file <48-char random token, mode 600>. Then go test -run TestNativeLiveRuntime -v in P2P-AI-Nodes/Go/internal/node with P2P_NEXUS_RUNTIME_LIVE_URL and P2P_NEXUS_RUNTIME_LIVE_TOKEN_FILE set. The pass list in the test is built from the runtime's own answers (test only, not a parity result).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (tests); exit code 0; duration 1.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `42967e2faa1d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `logs/runtime.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_085704Z_nexus-native-live_42967e2`
