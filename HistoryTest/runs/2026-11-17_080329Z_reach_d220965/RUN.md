# 2026-11-17_080329Z_reach_d220965 — Phase 3b unit suites: Go reach agent and commands, Go gateway with the rendezvous, TypeScript directory

- **Date (UTC) / duration:** 2026-11-17T08:03:29Z / 159.3 s
- **Requested by / task or thread:** ADR-026 phase 3b: rendezvous fallback
- **Commit / branch / PR:** d2209655418fe1540c11edf774db0c6dc3d4ab56 / claude/project-thread-vldxj2
- **Area / components under test:** reach (unit test)
- **Machine:** cloud container

## What was tested and why

The rendezvous server and client in internal/reach (vectors, rendezvous-only QUIC, rendezvous carrying the punch when the relay cannot, refusals), p2preach and p2pegress flags and the rendezvous command, the Go gateway port (vectors accepted as real registrations, full exchange, refusals, mounting, config), the TypeScript directory port (the same), with go vet.

## How it was run

bash -c with go vet and go test (GOTOOLCHAIN=go1.27.4, -race for the reach package's rendezvous, punch and relay tests), then npm test in decentralized/directory.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 14, failed 0, skipped 6 (packages); exit code 0; duration 159.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d2209655418f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_080329Z_reach_d220965`
