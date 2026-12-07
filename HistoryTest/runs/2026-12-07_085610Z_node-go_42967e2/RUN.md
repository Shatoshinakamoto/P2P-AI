# 2026-12-07_085610Z_node-go_42967e2 — NR-8 node: full Go node suite with the native NEXUS lane

- **Date (UTC) / duration:** 2026-12-07T08:56:10Z / 46.0 s
- **Requested by / task or thread:** W1 NEXUS runtime thread (NR-8)
- **Commit / branch / PR:** 42967e2faa1df6291b4fde00dc6b61a2b0b8f7e5 / claude/project-thread-hkmdqq
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Full Go node module test suite after NR-8: native lane against a fake nexus-runtime (parity-pinned containers only, nexus/ names only to the runtime with prefix stripped, no Ollama fallback, lane down on 5xx, profile token cap, licence pool needs the runtime's own feature, proxy/runtime handshakes never confused, Ollama models named nexus/ hidden, capabilities/status/run_inference/load/embed), config validation, parity native-pin parsing, plus every existing node test.

## How it was run

cd P2P-AI-Nodes/Go && go vet ./... && go test ./... -count=1 (cloud container). The live-runtime test is skipped here (separate run).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 13, failed 0, skipped 8 (packages); exit code 0; duration 46.0 s.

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
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_085610Z_node-go_42967e2`
