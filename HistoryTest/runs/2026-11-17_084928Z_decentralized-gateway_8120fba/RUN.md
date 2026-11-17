# 2026-11-17_084928Z_decentralized-gateway_8120fba — gateway-core and decentralized gateway tests after the move

- **Date (UTC) / duration:** 2026-11-17T08:49:28Z / 38.3 s
- **Requested by / task or thread:** decide-gateway-language-parity
- **Commit / branch / PR:** 8120fbab81b26f63890169fe4b3c392fd273b502 / claude/project-thread-et91s1
- **Area / components under test:** decentralized-gateway (unit test)
- **Machine:** cloud container

## What was tested and why

gateway-core moved from P2P-AI-Gateways/TypeScript; the TLS test fixture moved from the removed Rust gateway; decentralized/gateway now links ../gateway-core. Check both suites.

## How it was run

npm ci && npm test in decentralized/gateway-core, then decentralized/protocol build, then npm ci && npm test in decentralized/gateway.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 144, failed 0, skipped not counted; exit code 0; duration 38.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd decentralized/gateway-core && npm ci && npm test; cd ../protocol && npm ci && npm run build; cd ../gateway && npm ci && npm test

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084928Z_decentralized-gateway_8120fba`
