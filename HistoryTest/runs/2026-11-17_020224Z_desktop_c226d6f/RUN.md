# 2026-11-17_020224Z_desktop_c226d6f — Desktop view: tests, build, audit and UI smoke with Save to this setup and Agent runs

- **Date (UTC) / duration:** 2026-11-17T02:02:24Z / 8.8 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** c226d6f24ef7322f5bc688412dfd5c1fdacd341c / not recorded
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

The React view after G-5 and saving gateway settings: the saved list with hostile text, a refused save, a good save, Remove, plus every earlier page in light and dark.

## How it was run

npm test, npm run build, npm audit --omit=dev, node tests/ui-smoke.mjs on the mocked IPC

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 32, failed 0, skipped 0; exit code 0; duration 8.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c226d6f24ef7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/shots5/audit-dark.png`: other evidence
- `artifacts/shots5/containers-light.png`: other evidence
- `artifacts/shots5/explain-light.png`: other evidence
- `artifacts/shots5/gwsettings-light.png`: other evidence
- `artifacts/shots5/home-light.png`: other evidence
- `artifacts/shots5/keys-dark.png`: other evidence
- `artifacts/shots5/missions-dark.png`: other evidence
- `artifacts/shots5/nodes-dark.png`: other evidence
- `artifacts/shots5/nodes-light.png`: other evidence
- `artifacts/shots5/overview-dark.png`: other evidence
- `artifacts/shots5/overview-light.png`: other evidence
- `artifacts/shots5/setup-light.png`: other evidence
- `artifacts/shots5/tools-light.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_020224Z_desktop_c226d6f`
