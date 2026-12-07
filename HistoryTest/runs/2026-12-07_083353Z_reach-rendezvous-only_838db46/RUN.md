# 2026-12-07_083353Z_reach-rendezvous-only_838db46 — Rendezvous-only adverts: TS protocol + directory, Go node and gateway packages

- **Date (UTC) / duration:** 2026-12-07T08:33:53Z / 197.3 s
- **Requested by / task or thread:** W5 network reach thread, option C
- **Commit / branch / PR:** 838db46c8a0d66fdd5284a607812a235271354c9 / claude/project-thread-1k8n99
- **Area / components under test:** reach-rendezvous-only (unit test)
- **Machine:** cloud container

## What was tested and why

ADR-026 option C: adverts with no relay but rendezvous services and public STUN servers. Checks the TypeScript reference vectors, the directory that reads adverts, the Go node parser and punch-only pick, and the Go gateway byte match plus refusal codes and config validation, with full package regressions.

## How it was run

bash /tmp/rn/run-rv.sh from the repository root (npm test in decentralized/protocol and decentralized/directory; go vet + go test -count=1 on the node and gateway packages, then the named tests verbosely).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0 (tests); exit code 0; duration 197.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Copy the script from command.txt notes or run the same npm test / go test commands listed in the log.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_083353Z_reach-rendezvous-only_838db46`
