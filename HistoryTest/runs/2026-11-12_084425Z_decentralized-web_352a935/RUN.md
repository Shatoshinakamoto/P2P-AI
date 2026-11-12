# 2026-11-12_084425Z_decentralized-web_352a935 — Phone-width browser check with More tab and API keys

- **Date (UTC) / duration:** 2026-11-12T08:44:25Z / 2.0 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** 352a93572861f6594218a4a999ac658c07fc7db3 / not recorded
- **Area / components under test:** decentralized-web (e2e test)
- **Machine:** cloud container

## What was tested and why

decentralized/web/scripts/phone-check.mjs at 390x844 in Chromium: chat, projects, admin, create and revoke an API key (secret not in browser storage), every More section, tab bar fit, no console or CSP errors

## How it was run

node decentralized/web/scripts/phone-check.mjs <run artifacts dir>, mock Ollama and a real gateway on 127.0.0.1 with per-run random secrets

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `352a93572861` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_084425Z_decentralized-web_352a935`
