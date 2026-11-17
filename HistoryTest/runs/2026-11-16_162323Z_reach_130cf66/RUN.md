# 2026-11-16_162323Z_reach_130cf66 — Advert reach field (ADR-026 phase 0b): shared vectors in every parser, full suites

- **Date (UTC) / duration:** 2026-11-16T16:23:23Z / 399.7 s
- **Requested by / task or thread:** Design STUN auto-connect without port forwarding
- **Commit / branch / PR:** 130cf6633bdfb6b28e345ff8fd418e86a9724487 / not recorded
- **Area / components under test:** reach (unit test)
- **Machine:** cloud container

## What was tested and why

The optional reach object and relay-name endpoints: the TypeScript reference, directory and decentralized gateway, the five nodes (Go, Python, TypeScript, Rust, C++) and the Go gateway (builds the vector's exact bytes; hub choice parser). 11 shared refusal cases each. Full suites to show nothing else changed.

## How it was run

reach0b.sh (text in NOTES): npm test x3 (decentralized), go vet + go test ./... (Go node, Go gateway), pytest (Python node, venv with requirements.txt), npm test (TS node), cargo fmt --check + cargo test (Rust), cmake build + ctest (C++, deps from pinned tags via FETCHCONTENT_SOURCE_DIR_*).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 13, failed 0, skipped 0 (packages); exit code 0; duration 399.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash reach0b.sh from the repository root

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_162323Z_reach_130cf66`
