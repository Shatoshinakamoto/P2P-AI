# 2026-11-17_084851Z_gateway-conformance_8120fba — Conformance suite on the Go and decentralized gateways after ADR-030

- **Date (UTC) / duration:** 2026-11-17T08:48:51Z / 17.2 s
- **Requested by / task or thread:** decide-gateway-language-parity
- **Commit / branch / PR:** 8120fbab81b26f63890169fe4b3c392fd273b502 / claude/project-thread-et91s1
- **Area / components under test:** gateway-conformance (integration test)
- **Machine:** cloud container

## What was tested and why

After removing the Python, TypeScript and Rust gateways and moving the TypeScript core to decentralized/gateway-core, check the gateway contract still passes on Go and on the decentralized gateway (which now builds gateway-core from its new path).

## How it was run

python3 P2P-AI-Gateways/conformance/run.py --gateway go,dts on loopback with the mock node; runner unit tests first.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 10, failed 0, skipped 0 (tests); exit code 0; duration 17.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -m unittest P2P-AI-Gateways/conformance/test_run.py && python3 P2P-AI-Gateways/conformance/run.py --gateway go,dts

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084851Z_gateway-conformance_8120fba`
