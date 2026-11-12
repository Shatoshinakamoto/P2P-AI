# 2026-11-12_084350Z_decentralized-web_0e52cb6 — Web app tests after P2P-Web parity

- **Date (UTC) / duration:** 2026-11-12T08:43:50Z / 4.1 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** 0e52cb6f48804c3896bf491925c3dbbdb8dd753e / not recorded
- **Area / components under test:** decentralized-web (unit test)
- **Machine:** cloud container

## What was tested and why

vitest suite of decentralized/web including the new More tab and Admin API keys tests (secret shown once and never stored, revoke confirm, root key not revocable, hostile names as text)

## How it was run

npx vitest run in decentralized/web

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 4.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `0e52cb6f4880` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_084350Z_decentralized-web_0e52cb6`
