# 2026-12-07_080057Z_gateway-go_91b1e5e — Gateway Go suite with settings-share disk persistence

- **Date (UTC) / duration:** 2026-12-07T08:00:57Z / 132.9 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 91b1e5ec0de9815b8a4171e5a86936cb676da7d7 / not recorded
- **Area / components under test:** gateway-go (unit test)
- **Machine:** cloud container

## What was tested and why

Full Go test suite of P2P-AI-Gateways/Go incl. TestSettingsSharesSurviveRestart and TestSettingsSharesDirMustBeAbsolute.

## How it was run

go test ./... in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 132.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go test ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_080057Z_gateway-go_91b1e5e`
