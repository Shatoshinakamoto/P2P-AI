# 2026-11-14_185003Z_autopilot_c6a5c9e — Compose config passes GATEWAY_EXPERIENCE_HINTS; smoke script compiles (re-run with placeholders)

- **Date (UTC) / duration:** 2026-11-14T18:50:03Z / 0.3 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve
- **Commit / branch / PR:** c6a5c9e5978387215f3693957ca9b935135049b1 / not recorded
- **Area / components under test:** autopilot (integration test)
- **Machine:** cloud container

## What was tested and why

The gateway service in deploy/compose.yml resolves GATEWAY_EXPERIENCE_HINTS (default false, and true when set with GATEWAY_EXPERIENCE=true); smoke_autopilot.py compiles with the new experience_hint counter. Re-run of the invalid run 2026-11-14_184947Z_autopilot_c6a5c9e.

## How it was run

docker compose config with throw-away placeholder values for the three required variables (not real secrets; cloud container); grep of the resolved gateway environment; python3 -m py_compile

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c6a5c9e59783` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_185003Z_autopilot_c6a5c9e`
