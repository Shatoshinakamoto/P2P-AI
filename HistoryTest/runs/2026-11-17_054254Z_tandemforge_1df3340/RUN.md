# 2026-11-17_054254Z_tandemforge_1df3340 — Browser check of the P2P-AI gateways page

- **Date (UTC) / duration:** 2026-11-17T05:42:54Z / not recorded
- **Requested by / task or thread:** client-discovery-C2
- **Commit / branch / PR:** 1df3340 / TandemForge:claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (manual test)
- **Machine:** cloud container

## What was tested and why

The built desktop UI served by the TandemForge backend with one environment connection, one local and one typed public connection; checks that the page lists all three and that consent on the public gateway stays disabled until the acknowledgement is ticked.

## How it was run

vite build; server.py on port 8011 with a scratch database; two connections added through the API; Playwright (Chromium) script gwshot.cjs takes two screenshots and prints the button states.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `scratchpad/gwcheck` on 2026-11-17T05:42:54Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `1df3340` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gwcheck/gateways-bottom.png`: log of the run
- `logs/gwcheck/gateways-top.png`: log of the run
- `logs/gwcheck/gwshot.cjs`: log of the run
- `logs/gwcheck/playwright-output.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_054254Z_tandemforge_1df3340`
