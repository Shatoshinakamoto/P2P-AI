# 2026-11-17_020446Z_volunteer_c226d6f — compose.yml loads gateway-settings.env and keeps its own settings on top

- **Date (UTC) / duration:** 2026-11-17T02:04:46Z / 0.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** c226d6f24ef7322f5bc688412dfd5c1fdacd341c / not recorded
- **Area / components under test:** volunteer (integration test)
- **Machine:** cloud container

## What was tested and why

The optional env_file for the gateway service: the stack config is valid without the file, a saved setting reaches the gateway, and a saved value for a key compose.yml sets (GATEWAY_P2P_ONLY=false) is overridden by compose.yml (true).

## How it was run

docker compose --profile gateway config with placeholder .env values, before and after writing a two-line gateway-settings.env (removed afterwards)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 0, skipped not counted; exit code 0; duration 0.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c226d6f24ef7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/compose-precedence.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_020446Z_volunteer_c226d6f`
