# 2026-12-01_071148Z_nexus-live_3946d1b — E1b Go node against a real nexus-proxy (P2P-AI profile, mock upstream)

- **Date (UTC) / duration:** 2026-12-01T07:11:48Z / 2.5 s
- **Requested by / task or thread:** Nexus runtime thread, ADR-038 E1
- **Commit / branch / PR:** 3946d1b9228bf6564fe8c3e01437f8853a9c4245 / PR 648
- **Area / components under test:** nexus-live (integration test)
- **Machine:** cloud container

## What was tested and why

The Go node's Nexus client against a real nexus-proxy binary (nexus-engine 6f1bf53, built natively with cargo build --release -p nexus-proxy) in its P2P-AI profile with a fresh random token and the proxy's built-in mock upstream: handshake, streamed generate, streamed chat, embed.

## How it was run

Start nexus-proxy with NEXUS_PROFILE=p2p-ai, NEXUS_MOCK_OLLAMA=1 and a token file on 127.0.0.1:11435, then go test ./internal/node -run TestNexusLiveProxy with P2P_NEXUS_LIVE_URL and P2P_NEXUS_LIVE_TOKEN_FILE. The token file is deleted afterwards and never recorded.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (tests); exit code 0; duration 2.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cargo build --release -p nexus-proxy in nexus-engine at 6f1bf53; then the same commands (see command.txt)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_071148Z_nexus-live_3946d1b`
