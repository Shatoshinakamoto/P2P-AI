# 2026-12-07_085349Z_gateway_42967e2 — NR-8 gateway: full Go gateway suite with native-lane routing and /v1/models engine

- **Date (UTC) / duration:** 2026-12-07T08:53:49Z / 135.4 s
- **Requested by / task or thread:** W1 NEXUS runtime thread (NR-8)
- **Commit / branch / PR:** 42967e2faa1df6291b4fde00dc6b61a2b0b8f7e5 / claude/project-thread-hkmdqq
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Full Go gateway module test suite after NR-8: nativeModelsOf (lane, runtime version, gateway pass list with native pin), setLoaded dropping unconfirmed nexus/ names, /v1/models p2p.engine and p2p.engines, parity list optional runtime_model/runtime_digest keys, plus every existing gateway test.

## How it was run

cd P2P-AI-Gateways/Go && go test ./... -count=1 (Go toolchain from go.mod, cloud container).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 135.4 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_085349Z_gateway_42967e2`
