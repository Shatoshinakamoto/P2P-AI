# 2026-11-12_085130Z_decentralized-interop_03ce843 — P2P-Web with the decentralized gateway (check-web)

- **Date (UTC) / duration:** 2026-11-12T08:51:30Z / 2.0 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** 03ce8435306f47148ddadf6f4cb0a2dcbd249280 / not recorded
- **Area / components under test:** decentralized-interop (e2e test)
- **Machine:** cloud container

## What was tested and why

Original web app P2P-Web with a throw-away decentralized gateway as GATEWAY_URL: sign in, gateway status, Decentralized network page at 390x844, admin key never in the browser

## How it was run

node decentralized/run.mjs check-web (after npx next build in P2P-AI-Web/TypeScript and the gateway build)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `03ce8435306f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_085130Z_decentralized-interop_03ce843`
