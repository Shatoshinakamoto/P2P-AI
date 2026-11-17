# 2026-11-17_085406Z_decentralized-gateway_dbacfaa — Decentralized gateway suite with DGW_ACCOUNTS_HASH=pbkdf2 and the directory POST address check

- **Date (UTC) / duration:** 2026-11-17T08:54:06Z / 34.1 s
- **Requested by / task or thread:** Sweep open security to-dos
- **Commit / branch / PR:** dbacfaadf5286d3b268a2361cb7e3cd3911af763 / claude/project-thread-1x3ij1
- **Area / components under test:** decentralized-gateway (unit test)
- **Machine:** cloud container

## What was tested and why

PBKDF2 option for FIPS (store, verify, switching both ways re-hashes at sign-in, out-of-range counts refused, config allow-list) and the advertiser POST moved from fetch to http(s).request with connectLookup (redirect and status tests kept).

## How it was run

build P2P-AI-Gateways/TypeScript and decentralized/protocol, then npm ci; npm test

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 81, failed 0, skipped 0 (packages); exit code 0; duration 34.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `dbacfaadf528` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085406Z_decentralized-gateway_dbacfaa`
