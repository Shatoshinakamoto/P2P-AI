# 2026-11-16_151904Z_reach-design_66e7b44 — CVE lookup for quic-go proposed by the NAT traversal design (ADR-026)

- **Date (UTC) / duration:** 2026-11-16T15:19:04Z / 1.7 s
- **Requested by / task or thread:** Design STUN auto-connect without port forwarding
- **Commit / branch / PR:** 66e7b44835cf4b5347fa7e388698a12849013efc (plus uncommitted changes) / not recorded
- **Area / components under test:** reach-design (scan test)
- **Machine:** cloud container

## What was tested and why

Design-only PR proposes quic-go for phase 2. CLAUDE.md section 2 asks for a live CVE check of every dependency proposed.

## How it was run

curl to proxy.golang.org (latest version), OSV.dev query API (all advisories, and those affecting 0.65.0), CISA KEV JSON feed.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash depcheck.sh (the command in command.txt)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_151904Z_reach-design_66e7b44`
