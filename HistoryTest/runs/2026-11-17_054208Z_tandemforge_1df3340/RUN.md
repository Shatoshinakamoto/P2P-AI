# 2026-11-17_054208Z_tandemforge_1df3340 — TandemForge desktop type check, i18n check and lint (Gateways page)

- **Date (UTC) / duration:** 2026-11-17T05:42:08Z / 11.3 s
- **Requested by / task or thread:** client-discovery-C2
- **Commit / branch / PR:** 1df3340 / TandemForge:claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (build test)
- **Machine:** cloud container

## What was tested and why

tsc --noEmit, the i18n key check and eslint on the new page and catalog.

## How it was run

tsc, node scripts/check-i18n.mjs, eslint, chained in one shell line.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 11.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `1df3340` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_054208Z_tandemforge_1df3340`
